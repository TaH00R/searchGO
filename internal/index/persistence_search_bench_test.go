package index

import (
	"path/filepath"
	"testing"

	"search-engine/internal/document"
)

func BenchmarkCorpusPersistenceWarmSearch(b *testing.B) {
	idx, cfg := loadBenchmarkCorpus(b)

	directory := b.TempDir()

	queries := []struct {
		name  string
		query string
		mode  string
	}{
		{"NewYork", "new york", "and"},
		{"ArtificialIntelligence", "artificial intelligence", "or"},
		{"StockMarket", "stock market", "or"},
		{"SingleTerm", "market", "or"},
		{"MultipleTerms", "new york stock exchange", "or"},
		{"MissingTerm", "zzzznonexistentterm", "or"},
	}

	for _, format := range []IndexFormat{
		FormatGOB,
		FormatSGIDX,
	} {
		path := filepath.Join(
			directory,
			"corpus."+string(format),
		)

		if err := idx.SaveFile(path, cfg, format); err != nil {
			b.Fatal(err)
		}

		loaded, analyzerConfig, err := LoadFile(path)
		if err != nil {
			b.Fatal(err)
		}

		processor := document.NewProcessor(analyzerConfig)

		ranker, err := NewBM25Ranker(
			loaded,
			DefaultBM25Config(),
		)

		if err != nil {
			b.Fatal(err)
		}

		adaptive, err := NewAdaptiveRanker(
			ranker,
			DefaultPlannerConfig(),
		)

		if err != nil {
			b.Fatal(err)
		}

		b.Run(string(format), func(b *testing.B) {
			for _, query := range queries {
				b.Run(query.name, func(b *testing.B) {
					opts := DefaultAdaptiveSearchOptions()

					opts.Mode = query.mode
					opts.Rank = "bm25"
					opts.Limit = 10

					b.ReportAllocs()

					for b.Loop() {
						terms := processor.AnalyzeQuery(
							query.query,
							"en",
						)

						_, err := adaptive.Execute(
							terms,
							opts,
						)

						if err != nil {
							b.Fatal(err)
						}
					}

					b.ReportMetric(
						float64(b.N)/b.Elapsed().Seconds(),
						"queries/sec",
					)
				})
			}
		})
	}
}
