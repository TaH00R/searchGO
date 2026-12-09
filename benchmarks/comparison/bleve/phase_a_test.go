package comparison

import (
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"
)

func BenchmarkPhaseATopK(b *testing.B) {
	f := buildFixture(b)
	for _, mode := range []string{"and", "or"} {
		for _, q := range queries {
			terms := f.processor.AnalyzeQuery(q, "en")
			opts := makeOptions(mode)
			opts.RequireExactCount = false
			b.Run(mode+"/"+q, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					_, e := f.searchgo.Execute(terms, opts)
					if e != nil {
						b.Fatal(e)
					}
				}
			})
		}
	}
}
func TestPhaseAMixed(t *testing.T) {
	f := buildFixture(t)
	work := suiteWorkloads(t, f)
	for _, exact := range []bool{true, false} {
		for _, w := range work {
			opts := w.opts
			opts.RequireExactCount = exact
			for i := 0; i < 100; i++ {
				_, e := f.searchgo.Execute(w.terms, opts)
				require(t, e)
			}
		}
		for _, n := range []int{1, 4, 12, 24, 48} {
			for round := 1; round <= 5; round++ {
				gate := make(chan struct{})
				var ready, done sync.WaitGroup
				ready.Add(n)
				done.Add(n)
				samples := make([][]int64, n)
				for worker := 0; worker < n; worker++ {
					go func(worker int) {
						defer done.Done()
						a := make([]int64, 2000)
						ready.Done()
						<-gate
						for i := range a {
							w := work[(i+worker)%len(work)]
							opts := w.opts
							opts.RequireExactCount = exact
							s := time.Now()
							r, e := f.searchgo.Execute(w.terms, opts)
							a[i] = time.Since(s).Nanoseconds()
							if e != nil || len(r.Results) != w.hits || (exact && (!r.TotalMatchesExact || uint64(r.TotalMatches) != w.total)) {
								t.Errorf("invalid response worker=%d", worker)
								return
							}
						}
						samples[worker] = a
					}(worker)
				}
				ready.Wait()
				s := time.Now()
				close(gate)
				done.Wait()
				elapsed := time.Since(s)
				if t.Failed() {
					t.FailNow()
				}
				all := make([]int64, 0, n*2000)
				for _, a := range samples {
					all = append(all, a...)
				}
				sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
				p := func(q int) int64 { return all[(len(all)*q+99)/100-1] }
				zeros := 0
				for _, v := range all {
					if v == 0 {
						zeros++
					}
				}
				fmt.Printf("mixed engine=SearchGO exact=%t workers=%d round=%d samples=%d qps=%.3f p50_ns=%d p95_ns=%d p99_ns=%d max_ns=%d zeros=%d\n", exact, n, round, len(all), float64(len(all))/elapsed.Seconds(), p(50), p(95), p(99), all[len(all)-1], zeros)
			}
		}
	}
}
