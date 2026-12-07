package retrieval

import (
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index/indextest"
)

func BenchmarkCorpusSearch(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	processor := document.NewProcessor(cfg)

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	queries := []struct {
		name  string
		query string
	}{
		{"NewYork", "new york"},
		{"MicrosoftWindows", "microsoft windows"},
		{"OilPrices", "oil prices"},
		{"WorldCup", "world cup"},
		{"Computer", "computer"},
		{"HighFrequency", "the"},
		{"NoMatches", "zzznomatchzzz"},
	}

	for _, query := range queries {
		b.Run(query.name, func(b *testing.B) {
			terms := processor.AnalyzeQuery(
				query.query,
				"en",
			)

			for _, rank := range []string{
				"boolean",
				"tfidf",
				"bm25",
			} {
				for _, mode := range []string{
					"and",
					"or",
				} {
					b.Run(rank+"/"+mode, func(b *testing.B) {
						opts := SearchOptions{
							Mode:  mode,
							Rank:  rank,
							Limit: 10,
						}

						initial, err := ranker.Execute(
							terms,
							opts,
						)

						if err != nil {
							b.Fatal(err)
						}

						b.ReportAllocs()
						b.ResetTimer()

						for i := 0; i < b.N; i++ {
							_, err := ranker.Execute(
								terms,
								opts,
							)

							if err != nil {
								b.Fatal(err)
							}
						}

						b.StopTimer()

						b.ReportMetric(
							float64(initial.TotalMatches),
							"matches/query",
						)

						b.ReportMetric(
							float64(b.N)/b.Elapsed().Seconds(),
							"queries/sec",
						)
					})
				}
			}
		})
	}
}

func BenchmarkCorpusBM25Parallel(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	processor := document.NewProcessor(cfg)

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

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

	opts := DefaultSearchOptions()

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0

		for pb.Next() {
			_, err := ranker.Execute(
				analyzed[i],
				opts,
			)

			if err != nil {
				b.Error(err)
				return
			}

			i++

			if i == len(analyzed) {
				i = 0
			}
		}
	})

	b.StopTimer()

	b.ReportMetric(
		float64(b.N)/b.Elapsed().Seconds(),
		"queries/sec",
	)
}

func BenchmarkCorpusRankerInitialization(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)

	cfg := DefaultBM25Config()

	b.ReportAllocs()

	for b.Loop() {
		_, err := NewBM25Ranker(idx, cfg)

		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCorpusEndToEnd(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	processor := document.NewProcessor(cfg)

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	opts := DefaultSearchOptions()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		terms := processor.AnalyzeQuery(
			"new york",
			"en",
		)

		_, err := ranker.Execute(terms, opts)

		if err != nil {
			b.Fatal(err)
		}
	}

	b.StopTimer()

	b.ReportMetric(
		float64(b.N)/b.Elapsed().Seconds(),
		"queries/sec",
	)
}
