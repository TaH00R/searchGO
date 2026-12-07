package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func retrievalBenchmarkIndex() *index.InvertedIndex {
	rng := rand.New(rand.NewSource(42))

	fixture := &indexFixture{
		documents: make([]index.Document, 60000),
		terms:     make(map[string][]index.Posting),
	}

	distribution := []struct {
		name        string
		probability int
	}{
		{"common", 80},
		{"frequent", 40},
		{"medium", 10},
		{"rare", 1},
	}

	for i := range fixture.documents {
		fixture.documents[i].Length =
			uint32(rng.Intn(200) + 50)

		for _, term := range distribution {
			if rng.Intn(100) < term.probability {
				fixture.terms[term.name] = append(
					fixture.terms[term.name],
					index.Posting{
						DocID:     uint32(i),
						Frequency: uint32(rng.Intn(10) + 1),
					},
				)
			}
		}
	}

	return fixture.build()
}

func reportRetrievalMetrics(
	b *testing.B,
	scored int,
	total int,
) {
	b.ReportMetric(
		float64(scored),
		"scored/op",
	)

	if total > 0 {
		pruning := 100 * (1 - float64(scored)/float64(total))

		b.ReportMetric(
			pruning,
			"pruned-%",
		)
	}
}

func BenchmarkRetrievalStrategies(b *testing.B) {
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
		{"MissingTerm", []string{"common", "missing"}},
		{"MediumRare", []string{"medium", "rare"}},
		{"FrequentRare", []string{"frequent", "rare"}},
	}

	for _, tc := range cases {
		opts := SearchOptions{
			Mode:  "or",
			Rank:  "bm25",
			Limit: 10,
		}

		reference, err := ranker.ExecuteReference(
			tc.terms,
			opts,
		)

		if err != nil {
			b.Fatal(err)
		}

		maxscore := ranker.SearchTopKMaxScore(
			tc.terms,
			opts.Limit,
		)

		wand := ranker.SearchTopKWAND(
			tc.terms,
			opts.Limit,
		)

		if !reflect.DeepEqual(
			reference.Results,
			maxscore.Results,
		) {
			b.Fatalf(
				"%s: MaxScore ranking mismatch",
				tc.name,
			)
		}

		if !reflect.DeepEqual(
			reference.Results,
			wand.Results,
		) {
			b.Fatalf(
				"%s: WAND ranking mismatch",
				tc.name,
			)
		}

		b.Run(tc.name+"/DAAT", func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				response, err := ranker.Execute(
					tc.terms,
					opts,
				)

				if err != nil {
					b.Fatal(err)
				}

				retrievalResultSink = response.Results
			}

			b.StopTimer()

			reportRetrievalMetrics(
				b,
				reference.TotalMatches,
				reference.TotalMatches,
			)
		})

		b.Run(tc.name+"/MaxScore", func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				response := ranker.SearchTopKMaxScore(
					tc.terms,
					opts.Limit,
				)

				retrievalResultSink = response.Results
			}

			b.StopTimer()

			reportRetrievalMetrics(
				b,
				maxscore.Stats.DocumentsScored,
				reference.TotalMatches,
			)

			b.ReportMetric(
				float64(maxscore.Stats.CandidatesGenerated),
				"candidates/op",
			)

			b.ReportMetric(
				float64(maxscore.Stats.CandidatesPruned),
				"rejected/op",
			)
		})

		b.Run(tc.name+"/WAND", func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				response := ranker.SearchTopKWAND(
					tc.terms,
					opts.Limit,
				)

				retrievalResultSink = response.Results
			}

			b.StopTimer()

			reportRetrievalMetrics(
				b,
				wand.Stats.DocumentsScored,
				reference.TotalMatches,
			)

			b.ReportMetric(
				float64(wand.Stats.PivotSelections),
				"pivots/op",
			)

			b.ReportMetric(
				float64(wand.Stats.IteratorAdvances),
				"advances/op",
			)

			b.ReportMetric(
				float64(wand.Stats.PostingsSkipped),
				"skipped/op",
			)
		})
	}
}

var retrievalResultSink []SearchResult
