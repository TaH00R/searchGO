package retrieval

import (
	"fmt"
	"reflect"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index/indextest"
)

func benchmarkAdaptiveQuery(
	b *testing.B,
	r *AdaptiveRanker,
	terms []string,
) {
	b.Helper()

	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.RequireExactCount = false

	reference, err := r.ranker.ExecuteReference(
		terms,
		opts.SearchOptions,
	)

	if err != nil {
		b.Fatal(err)
	}

	strategies := []RetrievalStrategy{
		StrategyDAAT,
		StrategyMaxScore,
		StrategyWAND,
		StrategyBlockMax,
		StrategyAuto,
	}

	for _, strategy := range strategies {
		opts := opts
		opts.Strategy = strategy

		initial, err := r.Execute(terms, opts)

		if err != nil {
			b.Fatal(err)
		}

		if !reflect.DeepEqual(
			reference.Results,
			initial.Results,
		) {
			b.Fatalf(
				"strategy=%s ranking mismatch",
				strategy,
			)
		}

		name := string(strategy)

		if strategy == StrategyAuto {
			name += "-" + string(initial.Plan.Strategy)
		}

		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				response, err := r.Execute(
					terms,
					opts,
				)

				if err != nil {
					b.Fatal(err)
				}

				adaptiveBenchmarkSink = response
			}

			b.StopTimer()

			b.ReportMetric(
				float64(b.N)/b.Elapsed().Seconds(),
				"queries/sec",
			)

			b.ReportMetric(
				float64(reference.TotalMatches),
				"matches/op",
			)

			if initial.DocumentsScored >= 0 {
				reportRetrievalMetrics(
					b,
					initial.DocumentsScored,
					reference.TotalMatches,
				)
			}
		})
	}
}

func BenchmarkAdaptiveSynthetic(b *testing.B) {
	r := newTestAdaptiveRanker(
		b,
		retrievalBenchmarkIndex(),
	)

	cases := []struct {
		name  string
		terms []string
	}{
		{"SingleCommon", []string{"common"}},
		{"SingleRare", []string{"rare"}},
		{"CommonFrequent", []string{"common", "frequent"}},
		{"CommonRare", []string{"common", "rare"}},
		{"ThreeTerms", []string{"common", "frequent", "medium"}},
		{"FourTerms", []string{"common", "frequent", "medium", "rare"}},
		{"MediumRare", []string{"medium", "rare"}},
		{"FrequentRare", []string{"frequent", "rare"}},
		{"Missing", []string{"missing"}},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			benchmarkAdaptiveQuery(
				b,
				r,
				tc.terms,
			)
		})
	}
}

func BenchmarkAdaptiveCorpus(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)
	processor := document.NewProcessor(cfg)

	r := newTestAdaptiveRanker(b, idx)

	queries := []string{
		"new york",
		"microsoft windows",
		"oil prices",
		"world cup",
		"computer",
		"the",
		"international technology market",
		"government economic policy",
		"football championship results",
		"zzznomatchzzz",
	}

	for _, query := range queries {
		terms := processor.AnalyzeQuery(
			query,
			"en",
		)

		b.Run(query, func(b *testing.B) {
			benchmarkAdaptiveQuery(
				b,
				r,
				terms,
			)
		})
	}
}

func BenchmarkAdaptiveParallel(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)
	processor := document.NewProcessor(cfg)

	r := newTestAdaptiveRanker(b, idx)

	queries := []string{
		"new york",
		"microsoft windows",
		"oil prices",
		"world cup",
		"computer",
		"the",
	}

	analyzed := make([][]string, len(queries))

	for i, query := range queries {
		analyzed[i] = processor.AnalyzeQuery(
			query,
			"en",
		)
	}

	for _, exact := range []bool{true, false} {
		b.Run(fmt.Sprintf("ExactCount=%v", exact), func(b *testing.B) {
			opts := DefaultAdaptiveSearchOptions()
			opts.Mode = "or"
			opts.RequireExactCount = exact

			b.ReportAllocs()
			b.ResetTimer()

			b.RunParallel(func(pb *testing.PB) {
				i := 0

				for pb.Next() {
					terms := analyzed[i%len(analyzed)]

					response, err := r.Execute(
						terms,
						opts,
					)

					if err != nil {
						b.Error(err)
						return
					}

					if exact && !response.TotalMatchesExact {
						b.Error("incorrect count contract")
						return
					}

					i++
				}
			})

			b.StopTimer()

			b.ReportMetric(
				float64(b.N)/b.Elapsed().Seconds(),
				"queries/sec",
			)
		})
	}
}

func BenchmarkAdaptiveConstruction(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	for _, size := range []int{16, 32, 64, 128} {
		b.Run(fmt.Sprintf("Block%d", size), func(b *testing.B) {
			cfg := DefaultPlannerConfig()
			cfg.BlockSize = size

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				adaptive, err := NewAdaptiveRanker(
					ranker,
					cfg,
				)

				if err != nil {
					b.Fatal(err)
				}

				adaptiveConstructionSink = adaptive
			}

			b.StopTimer()

			b.ReportMetric(
				float64(adaptiveConstructionSink.bmw.BlockCount()),
				"blocks/op",
			)
		})
	}
}

var adaptiveBenchmarkSink AdaptiveSearchResponse
var adaptiveConstructionSink *AdaptiveRanker
