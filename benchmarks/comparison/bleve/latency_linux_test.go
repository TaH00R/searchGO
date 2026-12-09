package comparison

import (
	"sort"
	"sync"

	"testing"
	"time"
)

func TestLinuxLatency(t *testing.T) {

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
							s := time.Now()
							e := runs[i]((i + j) % len(work))
							samples[i*perWorker+j] = time.Since(s)
							if e != nil {
								errs <- e
								return
							}
						}
					}(i)
				}
				begin := time.Now()
				close(start)
				wg.Wait()
				elapsed := time.Since(begin)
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
