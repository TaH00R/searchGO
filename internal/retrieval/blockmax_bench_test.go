package retrieval

import (
	"fmt"
	"reflect"
	"testing"
	"unsafe"
)

func BenchmarkBlockMax(b *testing.B) {
	idx := retrievalBenchmarkIndex()

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	cases := []struct {
		name  string
		terms []string
	}{
		{"SingleCommon", []string{"common"}},
		{"CommonFrequent", []string{"common", "frequent"}},
		{"CommonRare", []string{"common", "rare"}},
		{"ThreeTerms", []string{"common", "frequent", "medium"}},
		{"FourTerms", []string{"common", "frequent", "medium", "rare"}},
		{"MediumRare", []string{"medium", "rare"}},
		{"FrequentRare", []string{"frequent", "rare"}},
	}

	for _, size := range []int{16, 32, 64, 128, 256} {
		bmw, err := NewBlockMaxRanker(
			ranker,
			size,
		)

		if err != nil {
			b.Fatal(err)
		}

		for _, tc := range cases {
			expected, err := ranker.ExecuteReference(
				tc.terms,
				SearchOptions{
					Mode:  "or",
					Rank:  "bm25",
					Limit: 10,
				},
			)

			if err != nil {
				b.Fatal(err)
			}

			response := bmw.SearchTopK(
				tc.terms,
				10,
			)

			if !reflect.DeepEqual(
				expected.Results,
				response.Results,
			) {
				b.Fatalf(
					"block=%d query=%s: ranking mismatch",
					size,
					tc.name,
				)
			}

			name := fmt.Sprintf(
				"Block%d/%s",
				size,
				tc.name,
			)

			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					blockMaxBenchmarkSink =
						bmw.SearchTopK(
							tc.terms,
							10,
						)
				}

				b.StopTimer()

				reportRetrievalMetrics(
					b,
					response.Stats.DocumentsScored,
					expected.TotalMatches,
				)

				b.ReportMetric(
					float64(response.Stats.BlocksSkipped),
					"blocks/op",
				)

				b.ReportMetric(
					float64(response.Stats.RangesSkipped),
					"ranges/op",
				)

				b.ReportMetric(
					float64(response.Stats.PostingsSkipped),
					"skipped/op",
				)

				b.ReportMetric(
					float64(response.Stats.PivotSelections),
					"pivots/op",
				)
			})
		}
	}
}

func BenchmarkBlockMaxConstruction(b *testing.B) {
	idx := retrievalBenchmarkIndex()

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	for _, size := range []int{16, 32, 64, 128, 256} {
		b.Run(
			fmt.Sprintf("Block%d", size),
			func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					bmw, err := NewBlockMaxRanker(
						ranker,
						size,
					)

					if err != nil {
						b.Fatal(err)
					}

					blockMaxConstructionSink = bmw
				}

				b.StopTimer()

				count := blockMaxConstructionSink.BlockCount()

				b.ReportMetric(
					float64(count),
					"blocks/op",
				)

				b.ReportMetric(
					float64(count)*float64(
						unsafe.Sizeof(scoreBlock{}),
					),
					"metadata-B/op",
				)
			},
		)
	}
}

var blockMaxBenchmarkSink BlockMaxResponse
var blockMaxConstructionSink *BlockMaxRanker
