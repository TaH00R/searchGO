package comparison

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/blevesearch/bleve/v2"

	"search-engine/internal/retrieval"
)

type parallelWorkload struct {
	text    string
	mode    string
	terms   []string
	options retrieval.AdaptiveSearchOptions
	matches uint64
}

func prepareParallelWorkloads(
	t testing.TB,
	f *fixture,
) []parallelWorkload {
	t.Helper()

	workloads := make(
		[]parallelWorkload,
		0,
		len(queries)*2,
	)

	for _, mode := range []string{"and", "or"} {
		for _, text := range queries {
			terms := f.processor.AnalyzeQuery(
				text,
				"en",
			)

			opts := makeOptions(mode)

			sg, err := f.searchgo.Execute(
				terms,
				opts,
			)
			require(t, err)

			request := bleve.NewSearchRequestOptions(
				makeBleveQuery(terms, mode),
				10,
				0,
				false,
			)

			bv, err := f.bleve.Search(request)
			require(t, err)

			if !sg.TotalMatchesExact {
				t.Fatalf(
					"non-exact match count: %s/%s",
					mode,
					text,
				)
			}

			if uint64(sg.TotalMatches) != bv.Total {
				t.Fatalf(
					"match mismatch: %s/%s SearchGO=%d Bleve=%d",
					mode,
					text,
					sg.TotalMatches,
					bv.Total,
				)
			}

			workloads = append(
				workloads,
				parallelWorkload{
					text:    text,
					mode:    mode,
					terms:   terms,
					options: opts,
					matches: bv.Total,
				},
			)
		}
	}

	return workloads
}

func BenchmarkParallelComparison(b *testing.B) {
	f := buildFixture(b)

	workloads := prepareParallelWorkloads(b, f)

	for _, multiplier := range []int{1, 2, 4} {
		b.Run(
			fmt.Sprintf("workers_x%d/SearchGO", multiplier),
			func(b *testing.B) {
				var workerID atomic.Uint64
				var completed atomic.Uint64

				b.ReportAllocs()
				b.SetParallelism(multiplier)
				b.ResetTimer()

				b.RunParallel(func(pb *testing.PB) {
					id := workerID.Add(1) - 1

					position := int(
						id % uint64(len(workloads)),
					)

					var localCompleted uint64

					for pb.Next() {
						w := workloads[position]

						result, err := f.searchgo.Execute(
							w.terms,
							w.options,
						)

						if err != nil {
							b.Error(err)
							return
						}

						if !result.TotalMatchesExact ||
							uint64(result.TotalMatches) != w.matches {
							b.Errorf(
								"invalid result: %s/%s",
								w.mode,
								w.text,
							)
							return
						}

						localCompleted++

						position++

						if position == len(workloads) {
							position = 0
						}
					}

					completed.Add(localCompleted)
				})

				b.StopTimer()

				if completed.Load() != uint64(b.N) {
					b.Fatalf(
						"completed %d of %d queries",
						completed.Load(),
						b.N,
					)
				}

				b.ReportMetric(
					float64(completed.Load())/
						b.Elapsed().Seconds(),
					"queries/sec",
				)
			},
		)

		b.Run(
			fmt.Sprintf("workers_x%d/Bleve", multiplier),
			func(b *testing.B) {
				var workerID atomic.Uint64
				var completed atomic.Uint64

				b.ReportAllocs()
				b.SetParallelism(multiplier)
				b.ResetTimer()

				b.RunParallel(func(pb *testing.PB) {
					id := workerID.Add(1) - 1

					position := int(
						id % uint64(len(workloads)),
					)

					requests := make(
						[]*bleve.SearchRequest,
						len(workloads),
					)

					for i, w := range workloads {
						requests[i] =
							bleve.NewSearchRequestOptions(
								makeBleveQuery(
									w.terms,
									w.mode,
								),
								10,
								0,
								false,
							)
					}

					var localCompleted uint64

					for pb.Next() {
						w := workloads[position]

						result, err := f.bleve.Search(
							requests[position],
						)

						if err != nil {
							b.Error(err)
							return
						}

						if result.Total != w.matches {
							b.Errorf(
								"invalid result: %s/%s",
								w.mode,
								w.text,
							)
							return
						}

						localCompleted++

						position++

						if position == len(workloads) {
							position = 0
						}
					}

					completed.Add(localCompleted)
				})

				b.StopTimer()

				if completed.Load() != uint64(b.N) {
					b.Fatalf(
						"completed %d of %d queries",
						completed.Load(),
						b.N,
					)
				}

				b.ReportMetric(
					float64(completed.Load())/
						b.Elapsed().Seconds(),
					"queries/sec",
				)
			},
		)
	}
}
