package persistence

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index/indextest"
	"search-engine/internal/retrieval"
)

func TestCorpusPersistenceRankingEquivalence(t *testing.T) {
	idx, cfg := indextest.LoadCorpus(t)

	directory := t.TempDir()

	gobPath := filepath.Join(directory, "corpus.gob")
	sgidxPath := filepath.Join(directory, "corpus.sgidx")

	if err := SaveFile(idx, gobPath, cfg, FormatGOB); err != nil {
		t.Fatal(err)
	}

	if err := SaveFile(idx, sgidxPath, cfg, FormatSGIDX); err != nil {
		t.Fatal(err)
	}

	gobIndex, gobConfig, err := LoadFile(gobPath)
	if err != nil {
		t.Fatal(err)
	}

	binaryIndex, binaryConfig, err := LoadFile(sgidxPath)
	if err != nil {
		t.Fatal(err)
	}

	if gobConfig != binaryConfig {
		t.Fatal("analyzer configuration mismatch")
	}

	indextest.AssertEqual(t, gobIndex, binaryIndex)

	processor := document.NewProcessor(gobConfig)

	gobRanker, err := retrieval.NewBM25Ranker(
		gobIndex,
		retrieval.DefaultBM25Config(),
	)
	if err != nil {
		t.Fatal(err)
	}

	binaryRanker, err := retrieval.NewBM25Ranker(
		binaryIndex,
		retrieval.DefaultBM25Config(),
	)
	if err != nil {
		t.Fatal(err)
	}

	gobAdaptive, err := retrieval.NewAdaptiveRanker(
		gobRanker,
		retrieval.DefaultPlannerConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	binaryAdaptive, err := retrieval.NewAdaptiveRanker(
		binaryRanker,
		retrieval.DefaultPlannerConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	queries := []string{
		"new york",
		"artificial intelligence",
		"stock market",
		"world cup",
		"oil prices",
		"microsoft windows",
		"economic growth",
		"space exploration",
		"international trade",
		"united states",
		"computer software",
		"technology",
		"sports",
		"market",
		"the",
		"new new york",
		"new york stock exchange",
		"zzzznonexistentterm",
		"market zzzznonexistentterm",
	}

	strategies := []retrieval.RetrievalStrategy{
		"auto",
		"reference",
		"daat",
		"maxscore",
		"wand",
		"blockmax",
	}

	checked := 0
	skipped := 0

	for _, query := range queries {
		terms := processor.AnalyzeQuery(query, "en")

		if len(terms) == 0 {
			continue
		}

		for _, mode := range []string{"and", "or"} {
			for _, strategy := range strategies {
				for _, limit := range []int{1, 10, 50} {
					for _, exact := range []bool{true, false} {
						opts := retrieval.AdaptiveSearchOptions{
							SearchOptions: retrieval.SearchOptions{
								Mode:  mode,
								Rank:  "bm25",
								Limit: limit,
							},
							Strategy:          strategy,
							RequireExactCount: exact,
						}

						name := fmt.Sprintf(
							"query=%q mode=%s strategy=%s k=%d exact=%t",
							query,
							mode,
							strategy,
							limit,
							exact,
						)

						gobResponse, gobErr := gobAdaptive.Execute(
							terms,
							opts,
						)

						binaryResponse, binaryErr := binaryAdaptive.Execute(
							terms,
							opts,
						)

						if (gobErr == nil) != (binaryErr == nil) {
							t.Fatalf("%s: acceptance mismatch", name)
						}

						if gobErr != nil {
							if gobErr.Error() != binaryErr.Error() {
								t.Fatalf("%s: error mismatch", name)
							}

							skipped++
							continue
						}

						if gobResponse.TotalMatches != binaryResponse.TotalMatches {
							t.Fatalf("%s: match count mismatch", name)
						}

						if gobResponse.TotalMatchesExact != binaryResponse.TotalMatchesExact {
							t.Fatalf("%s: exact-count mismatch", name)
						}

						if gobResponse.Plan.Strategy != binaryResponse.Plan.Strategy {
							t.Fatalf("%s: strategy mismatch", name)
						}

						if gobResponse.DocumentsScored != binaryResponse.DocumentsScored {
							t.Fatalf("%s: scored count mismatch", name)
						}

						if len(gobResponse.Results) != len(binaryResponse.Results) {
							t.Fatalf("%s: result count mismatch", name)
						}

						for i, expected := range gobResponse.Results {
							actual := binaryResponse.Results[i]

							if actual.DocID != expected.DocID {
								t.Fatalf(
									"%s: result %d document mismatch",
									name,
									i,
								)
							}

							if math.Float64bits(actual.Score) !=
								math.Float64bits(expected.Score) {
								t.Fatalf(
									"%s: result %d score mismatch: %.15f != %.15f",
									name,
									i,
									actual.Score,
									expected.Score,
								)
							}
						}

						checked++
					}
				}
			}
		}
	}

	if checked == 0 {
		t.Fatal("no successful ranking comparisons")
	}

	t.Logf("queries: %d", len(queries))
	t.Logf("successful ranking comparisons: %d", checked)
	t.Logf("rejected configurations: %d", skipped)
}
