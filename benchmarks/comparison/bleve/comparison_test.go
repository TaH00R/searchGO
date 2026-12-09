package comparison

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/blevesearch/bleve/v2"
	_ "github.com/blevesearch/bleve/v2/analysis/analyzer/custom"
	_ "github.com/blevesearch/bleve/v2/analysis/tokenizer/whitespace"
	"github.com/blevesearch/bleve/v2/search/query"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
)

type corpusDocument struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Language string `json:"language"`
}

type fixture struct {
	searchgo  *retrieval.AdaptiveRanker
	bleve     bleve.Index
	processor *document.Processor
	documents int
}

var queries = []string{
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

func require(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func buildFixture(t testing.TB) *fixture {
	t.Helper()

	path := os.Getenv("SEARCH_BENCH_CORPUS")

	if path == "" {
		path = "../../../data/ag-news.jsonl"
	}

	file, err := os.Open(path)
	require(t, err)
	defer file.Close()

	cfg := document.DefaultConfig()
	processor := document.NewProcessor(cfg)

	sg := index.New()

	mapping := bleve.NewIndexMapping()
	mapping.ScoringModel = "bm25"

	require(t, mapping.AddCustomAnalyzer(
		"shared_tokens",
		map[string]interface{}{
			"type":      "custom",
			"tokenizer": "whitespace",
		},
	))

	fields := bleve.NewDocumentMapping()
	fields.Dynamic = false

	body := bleve.NewTextFieldMapping()
	body.Analyzer = "shared_tokens"
	body.Store = false
	body.IncludeTermVectors = false
	body.IncludeInAll = false
	body.DocValues = false

	fields.AddFieldMappingsAt("body", body)

	mapping.DefaultMapping = fields
	mapping.DefaultAnalyzer = "shared_tokens"

	require(t, mapping.Validate())

	directory := t.TempDir()

	blevePath := filepath.Join(directory, "bleve")

	bv, err := bleve.New(blevePath, mapping)
	require(t, err)

	t.Cleanup(func() {
		if err := bv.Close(); err != nil {
			t.Error(err)
		}
	})

	scanner := bufio.NewScanner(file)
	scanner.Buffer(
		make([]byte, 64*1024),
		16*1024*1024,
	)

	seen := make(map[[32]byte]struct{})
	batch := bv.NewBatch()

	count := 0

	for scanner.Scan() {
		var raw corpusDocument

		require(t, json.Unmarshal(scanner.Bytes(), &raw))

		processed, err := processor.ProcessDocument(
			document.Document{
				Title:    raw.Title,
				Content:  raw.Text,
				Language: raw.Language,
			},
		)

		require(t, err)

		if _, exists := seen[processed.Document.Hash]; exists {
			continue
		}

		seen[processed.Document.Hash] = struct{}{}

		id := sg.AddDocument(processed)

		require(t, batch.Index(
			strconv.FormatUint(uint64(id), 10),
			map[string]interface{}{
				"body": strings.Join(
					processed.Analysis.Tokens,
					" ",
				),
			},
		))

		count++

		if count%1000 == 0 {
			require(t, bv.Batch(batch))
			batch = bv.NewBatch()
		}
	}

	require(t, scanner.Err())

	if batch.Size() > 0 {
		require(t, bv.Batch(batch))
	}

	if count != 60000 {
		t.Fatalf(
			"expected 60000 documents, got %d",
			count,
		)
	}

	bleveCount, err := bv.DocCount()
	require(t, err)

	if uint64(count) != bleveCount {
		t.Fatalf(
			"document count mismatch: SearchGO=%d Bleve=%d",
			count,
			bleveCount,
		)
	}

	indexPath := filepath.Join(directory, "searchgo.sgidx")

	require(t, persistence.SaveFile(
		sg,
		indexPath,
		cfg,
		persistence.FormatSGIDX,
	))

	sg, _, err = persistence.LoadFile(indexPath)
	require(t, err)

	ranker, err := retrieval.NewBM25Ranker(
		sg,
		retrieval.DefaultBM25Config(),
	)

	require(t, err)

	adaptive, err := retrieval.NewAdaptiveRanker(
		ranker,
		retrieval.DefaultPlannerConfig(),
	)

	require(t, err)

	return &fixture{
		searchgo:  adaptive,
		bleve:     bv,
		processor: processor,
		documents: count,
	}
}

func makeBleveQuery(terms []string, mode string) query.Query {
	parts := make([]query.Query, 0, len(terms))
	seen := make(map[string]bool, len(terms))

	for _, term := range terms {
		if term == "" || seen[term] {
			continue
		}

		seen[term] = true

		q := bleve.NewTermQuery(term)
		q.SetField("body")

		parts = append(parts, q)
	}

	if len(parts) == 0 {
		return bleve.NewMatchNoneQuery()
	}

	if len(parts) == 1 {
		return parts[0]
	}

	if mode == "and" {
		return bleve.NewConjunctionQuery(parts...)
	}

	return bleve.NewDisjunctionQuery(parts...)
}

func makeOptions(mode string) retrieval.AdaptiveSearchOptions {
	opts := retrieval.DefaultAdaptiveSearchOptions()

	opts.Mode = mode
	opts.Rank = "bm25"
	opts.Limit = 10
	opts.RequireExactCount = true

	return opts
}

func TestComparisonCorrectness(t *testing.T) {
	f := buildFixture(t)

	t.Logf("indexed documents: %d", f.documents)

	for _, mode := range []string{"and", "or"} {
		for _, text := range queries {
			name := mode + "/" + strings.ReplaceAll(
				text,
				" ",
				"_",
			)

			t.Run(name, func(t *testing.T) {
				terms := f.processor.AnalyzeQuery(text, "en")

				sg, err := f.searchgo.Execute(
					terms,
					makeOptions(mode),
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
					t.Fatal(
						"SearchGO returned non-exact match count",
					)
				}

				if uint64(sg.TotalMatches) != bv.Total {
					t.Fatalf(
						"match mismatch: SearchGO=%d Bleve=%d terms=%v",
						sg.TotalMatches,
						bv.Total,
						terms,
					)
				}

				if len(sg.Results) != len(bv.Hits) {
					t.Fatalf(
						"result count mismatch: SearchGO=%d Bleve=%d",
						len(sg.Results),
						len(bv.Hits),
					)
				}

				ids := make(map[string]bool, len(bv.Hits))

				for _, hit := range bv.Hits {
					ids[hit.ID] = true
				}

				overlap := 0

				for _, hit := range sg.Results {
					id := strconv.FormatUint(
						uint64(hit.DocID),
						10,
					)

					if ids[id] {
						overlap++
					}
				}

				overlapPercentage := 100.0

				if len(sg.Results) > 0 {
					overlapPercentage =
						float64(overlap) /
							float64(len(sg.Results)) *
							100
				}

				t.Logf(
					"terms=%v matches=%d top10_overlap=%d/%d overlap=%.2f%%",
					terms,
					sg.TotalMatches,
					overlap,
					len(sg.Results),
					overlapPercentage,
				)
			})
		}
	}
}

func BenchmarkComparison(b *testing.B) {
	f := buildFixture(b)

	for _, mode := range []string{"and", "or"} {
		for _, text := range queries {
			terms := f.processor.AnalyzeQuery(text, "en")
			opts := makeOptions(mode)

			request := bleve.NewSearchRequestOptions(
				makeBleveQuery(terms, mode),
				10,
				0,
				false,
			)

			sgResult, err := f.searchgo.Execute(
				terms,
				opts,
			)

			require(b, err)

			bvResult, err := f.bleve.Search(request)
			require(b, err)

			if !sgResult.TotalMatchesExact {
				b.Fatalf(
					"non-exact SearchGO result: %s/%s",
					mode,
					text,
				)
			}

			if uint64(sgResult.TotalMatches) != bvResult.Total {
				b.Fatalf(
					"non-equivalent query: %s/%s SearchGO=%d Bleve=%d",
					mode,
					text,
					sgResult.TotalMatches,
					bvResult.Total,
				)
			}

			if len(sgResult.Results) != len(bvResult.Hits) {
				b.Fatalf(
					"non-equivalent result count: %s/%s",
					mode,
					text,
				)
			}

			name := fmt.Sprintf(
				"%s/%s",
				mode,
				strings.ReplaceAll(text, " ", "_"),
			)

			b.Run(name+"/SearchGO", func(b *testing.B) {
				b.ReportAllocs()

				for b.Loop() {
					_, err := f.searchgo.Execute(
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

				b.ReportMetric(
					float64(sgResult.TotalMatches),
					"matches/op",
				)
			})

			b.Run(name+"/Bleve", func(b *testing.B) {
				b.ReportAllocs()

				for b.Loop() {
					_, err := f.bleve.Search(request)

					if err != nil {
						b.Fatal(err)
					}
				}

				b.ReportMetric(
					float64(b.N)/b.Elapsed().Seconds(),
					"queries/sec",
				)

				b.ReportMetric(
					float64(bvResult.Total),
					"matches/op",
				)
			})
		}
	}
}
