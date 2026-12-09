package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type Request struct {
	URL, Method, Body string
	Headers           map[string]string
	Expected          int
	Query             string
}
type Sample struct {
	ns   int64
	size int
	err  bool
}

func main() {
	var reqs []Request
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	if e = json.Unmarshal(b, &reqs); e != nil {
		panic(e)
	}
	if len(reqs) == 0 {
		panic("empty workload")
	}
	tr := &http.Transport{MaxIdleConns: 128, MaxIdleConnsPerHost: 64, DisableCompression: true}
	c := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	run := func(r Request) Sample {
		start := time.Now()
		req, e := http.NewRequest(r.Method, r.URL, bytes.NewBufferString(r.Body))
		if e != nil {
			panic(e)
		}
		for k, v := range r.Headers {
			req.Header.Set(k, v)
		}
		resp, e := c.Do(req)
		if e != nil {
			return Sample{time.Since(start).Nanoseconds(), 0, true}
		}
		n, e := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return Sample{time.Since(start).Nanoseconds(), int(n), e != nil || resp.StatusCode != 200}
	}
	for _, w := range []int{1, 4, 12, 24, 48} {
		for round := 1; round <= 3; round++ {
			for _, r := range reqs {
				run(r)
			}
			var wg sync.WaitGroup
			all := make([][]Sample, w)
			gate := make(chan struct{})
			var end time.Time
			for i := 0; i < w; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					<-gate
					a := make([]Sample, 0, 8192)
					for j := i; time.Now().Before(end); j++ {
						a = append(a, run(reqs[j%len(reqs)]))
					}
					all[i] = a
				}(i)
			}
			start := time.Now()
			end = start.Add(3 * time.Second)
			close(gate)
			wg.Wait()
			elapsed := time.Since(start).Seconds()
			var ns []int64
			bad, total, size := 0, 0, 0
			for _, a := range all {
				for _, s := range a {
					total++
					if s.err {
						bad++
					} else {
						ns = append(ns, s.ns)
						size += s.size
					}
				}
			}
			sort.Slice(ns, func(i, j int) bool { return ns[i] < ns[j] })
			p := func(f float64) float64 {
				if len(ns) == 0 {
					return 0
				}
				i := int(f * float64(len(ns)-1))
				return float64(ns[i]) / 1e6
			}
			avg := 0.
			if len(ns) > 0 {
				avg = float64(size) / float64(len(ns))
			}
			fmt.Printf("workers=%d round=%d requests=%d errors=%d seconds=%.6f successful_qps=%.3f p50_ms=%.6f p95_ms=%.6f p99_ms=%.6f p999_ms=%.6f max_ms=%.6f mean_response_bytes=%.2f\n", w, round, total, bad, elapsed, float64(len(ns))/elapsed, p(.5), p(.95), p(.99), p(.999), p(1), avg)
		}
	}
}
