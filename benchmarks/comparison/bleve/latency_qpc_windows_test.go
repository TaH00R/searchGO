package comparison

import (
	"sort"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

type qpcClock struct {
	counter   *syscall.LazyProc
	frequency int64
}

func newQPCClock(t *testing.T) qpcClock {
	t.Helper()
	dll := syscall.NewLazyDLL("kernel32.dll")
	c := qpcClock{counter: dll.NewProc("QueryPerformanceCounter")}
	freq := dll.NewProc("QueryPerformanceFrequency")
	ok, _, err := freq.Call(uintptr(unsafe.Pointer(&c.frequency)))
	if ok == 0 || c.frequency <= 0 {
		t.Fatalf("QPC frequency: %v", err)
	}
	require(t, c.counter.Find())
	t.Logf("qpc_frequency_hz=%d", c.frequency)
	return c
}
func (c qpcClock) now() int64 {
	var v int64
	ok, _, err := c.counter.Call(uintptr(unsafe.Pointer(&v)))
	if ok == 0 {
		panic(err)
	}
	return v
}
func (c qpcClock) duration(a, b int64) time.Duration {
	return time.Duration(float64(b-a) * 1e9 / float64(c.frequency))
}
func TestWindowsClockResolution(t *testing.T) {
	c := newQPCClock(t)
	for _, name := range []string{"Go", "QPC"} {
		samples := make([]time.Duration, 10000)
		zeros := 0
		for i := range samples {
			if name == "Go" {
				a := time.Now()
				samples[i] = time.Since(a)
			} else {
				a := c.now()
				samples[i] = c.duration(a, c.now())
			}
			if samples[i] == 0 {
				zeros++
			}
		}
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		t.Logf("clock=%s zeros=%d/%d median_ns=%d p99_ns=%d", name, zeros, len(samples), samples[4999], samples[9899])
	}
	a := c.now()
	time.Sleep(50 * time.Millisecond)
	d := c.duration(a, c.now())
	if d < 40*time.Millisecond {
		t.Fatalf("QPC sleep check: %v", d)
	}
	t.Logf("sleep_check=%v", d)
}

func TestWindowsLatencyQPC(t *testing.T) {
	clock := newQPCClock(t)
	f := buildFixture(t)
	work := suiteWorkloads(t, f)
	for _, n := range []int{1, 4, 12, 24, 48} {
		for round := 0; round < 5; round++ {
			engines := []string{"SearchGO", "Bleve"}
			if round%2 == 1 {
				engines[0], engines[1] = engines[1], engines[0]
			}
			for _, engine := range engines {
				const perWorker = 2000
				samples := make([]time.Duration, n*perWorker)
				runs := make([]func(int) error, n)
				for i := range runs {
					runs[i] = suiteWorker(f, work, engine)
					for j := range work {
						require(t, runs[i](j))
					}
				}
				var wg sync.WaitGroup
				start := make(chan struct{})
				errs := make(chan error, n)
				wg.Add(n)
				for i := 0; i < n; i++ {
					go func(i int) {
						defer wg.Done()
						<-start
						for j := 0; j < perWorker; j++ {
							s := clock.now()
							e := runs[i]((i + j) % len(work))
							samples[i*perWorker+j] = clock.duration(s, clock.now())
							if e != nil {
								errs <- e
								return
							}
						}
					}(i)
				}
				begin := clock.now()
				close(start)
				wg.Wait()
				elapsed := clock.duration(begin, clock.now())
				close(errs)
				for e := range errs {
					require(t, e)
				}
				sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
				zeros := 0
				for _, sample := range samples {
					if sample < 0 {
						t.Fatal("negative latency")
					}
					if sample == 0 {
						zeros++
					}
				}
				if elapsed <= 0 || zeros*2 >= len(samples) {
					t.Fatal("clock resolution insufficient")
				}
				t.Logf("zero_samples=%d/%d", zeros, len(samples))
				p := func(q int) float64 { return float64(samples[(len(samples)*q+99)/100-1]) / 1000 }
				t.Logf("engine=%s workers=%d round=%d requests=%d qps=%.2f p50_us=%.3f p95_us=%.3f p99_us=%.3f max_us=%.3f", engine, n, round+1, len(samples), float64(len(samples))/elapsed.Seconds(), p(50), p(95), p(99), p(100))
			}
		}
	}
}
