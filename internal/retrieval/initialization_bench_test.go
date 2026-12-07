package retrieval

import (
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index/indextest"
)

func BenchmarkCorpusInitialization(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	bm25Config := DefaultBM25Config()
	plannerConfig := DefaultPlannerConfig()

	b.Run("DocumentProcessor", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			document.NewProcessor(cfg)
		}
	})

	b.Run("BM25Ranker", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			_, err := NewBM25Ranker(idx, bm25Config)

			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("AdaptiveRanker", func(b *testing.B) {
		ranker, err := NewBM25Ranker(idx, bm25Config)
		if err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()

		for b.Loop() {
			_, err := NewAdaptiveRanker(
				ranker,
				plannerConfig,
			)

			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Complete", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			document.NewProcessor(cfg)

			ranker, err := NewBM25Ranker(
				idx,
				bm25Config,
			)

			if err != nil {
				b.Fatal(err)
			}

			_, err = NewAdaptiveRanker(
				ranker,
				plannerConfig,
			)

			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
