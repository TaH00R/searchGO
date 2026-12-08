package search

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
)

func createTestIndex(
	t testing.TB,
	format persistence.IndexFormat,
) string {
	t.Helper()

	cfg := document.DefaultConfig()
	cfg.RemoveStopWords = true

	processor := document.NewProcessor(cfg)
	idx := index.New()

	docs := []document.Document{
		{
			Title:    "Go Performance",
			URL:      "https://example.com/go",
			Content:  "go is fast",
			Language: "en",
		},
		{
			Title:    "Go Concurrency",
			URL:      "https://example.com/concurrency",
			Content:  "go go is concurrent",
			Language: "en",
		},
		{
			Title:    "Rust Performance",
			URL:      "https://example.com/rust",
			Content:  "rust is fast",
			Language: "en",
		},
	}

	for _, doc := range docs {
		processed, err := processor.ProcessDocument(doc)
		if err != nil {
			t.Fatal(err)
		}

		idx.AddDocument(processed)
	}

	path := filepath.Join(
		t.TempDir(),
		"test."+string(format),
	)

	if err := persistence.SaveFile(
		idx,
		path,
		cfg,
		format,
	); err != nil {
		t.Fatal(err)
	}

	return path
}

func createTestEngine(t testing.TB) *Engine {
	t.Helper()

	path := createTestIndex(
		t,
		persistence.FormatSGIDX,
	)

	engine, _, err := LoadEngine(
		path,
		DefaultEngineConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return engine
}

func TestLoadEngine(t *testing.T) {
	formats := []persistence.IndexFormat{
		persistence.FormatGOB,
		persistence.FormatSGIDX,
	}

	for _, format := range formats {
		t.Run(string(format), func(t *testing.T) {
			path := createTestIndex(t, format)

			engine, stats, err := LoadEngine(
				path,
				DefaultEngineConfig(),
			)

			if err != nil {
				t.Fatal(err)
			}

			if engine == nil {
				t.Fatal("expected initialized engine")
			}

			if stats.LoadDuration < 0 ||
				stats.InitDuration < 0 {
				t.Fatal("invalid initialization timings")
			}

			if engine.Stats().Documents != 3 {
				t.Fatal("unexpected document count")
			}
		})
	}
}

func TestLoadEngineInvalidPath(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"missing.sgidx",
	)

	engine, _, err := LoadEngine(
		path,
		DefaultEngineConfig(),
	)

	if err == nil {
		t.Fatal("expected index loading error")
	}

	if engine != nil {
		t.Fatal("unexpected initialized engine")
	}
}

func TestLoadEngineInvalidConfig(t *testing.T) {
	path := createTestIndex(
		t,
		persistence.FormatSGIDX,
	)

	tests := []struct {
		name   string
		change func(*EngineConfig)
	}{
		{
			name: "NegativeK1",
			change: func(cfg *EngineConfig) {
				cfg.BM25.K1 = -1
			},
		},
		{
			name: "InvalidB",
			change: func(cfg *EngineConfig) {
				cfg.BM25.B = 2
			},
		},
		{
			name: "InvalidBlockSize",
			change: func(cfg *EngineConfig) {
				cfg.Planner.BlockSize = 0
			},
		},
		{
			name: "InvalidMinPostings",
			change: func(cfg *EngineConfig) {
				cfg.Planner.MinPostings = 0
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultEngineConfig()
			tc.change(&cfg)

			engine, _, err := LoadEngine(path, cfg)

			if err == nil || engine != nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestEngineStats(t *testing.T) {
	engine := createTestEngine(t)
	stats := engine.Stats()

	if stats.Documents != 3 {
		t.Fatalf(
			"expected 3 documents, got %d",
			stats.Documents,
		)
	}

	if stats.Vocabulary != 4 {
		t.Fatalf(
			"expected vocabulary size 4, got %d",
			stats.Vocabulary,
		)
	}
}

func TestEngineSearch(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.DefaultAdaptiveSearchOptions()

	tests := []struct {
		query string
		mode  string
		count int
	}{
		{"go", "and", 2},
		{"rust", "and", 1},
		{"fast", "and", 2},
		{"go fast", "and", 1},
		{"go fast", "or", 3},
	}

	for _, tc := range tests {
		t.Run(tc.query+"/"+tc.mode, func(t *testing.T) {
			options := opts
			options.Mode = tc.mode

			response, err := engine.Search(
				tc.query,
				"en",
				options,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !response.TotalMatchesExact {
				t.Fatal("expected exact match count")
			}

			if response.TotalMatches != tc.count {
				t.Fatalf(
					"expected %d matches, got %d",
					tc.count,
					response.TotalMatches,
				)
			}

			if len(response.Results) != tc.count {
				t.Fatal("unexpected result count")
			}

			if response.Query != tc.query {
				t.Fatal("query mismatch")
			}

			if len(response.Terms) == 0 {
				t.Fatal("missing analyzed terms")
			}

			for _, hit := range response.Results {
				if hit.Title == "" || hit.URL == "" {
					t.Fatal("missing document metadata")
				}
			}

			if response.Timings.Total <
				response.Timings.Analysis {
				t.Fatal("invalid total duration")
			}
		})
	}
}

func TestEngineSearchEmpty(t *testing.T) {
	engine := createTestEngine(t)
	opts := retrieval.DefaultAdaptiveSearchOptions()

	for _, query := range []string{
		"",
		"   ",
		"the and is",
	} {
		_, err := engine.Search(
			query,
			"en",
			opts,
		)

		if err == nil {
			t.Fatalf(
				"expected empty-query error for %q",
				query,
			)
		}
	}
}

func TestEngineSearchMissingTerms(t *testing.T) {
	engine := createTestEngine(t)

	response, err := engine.Search(
		"nonexistentterm",
		"en",
		retrieval.DefaultAdaptiveSearchOptions(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 0 ||
		len(response.Results) != 0 {
		t.Fatal("expected no matching documents")
	}

	if !response.TotalMatchesExact {
		t.Fatal("expected exact match count")
	}
}

func TestEngineSearchInvalidOptions(t *testing.T) {
	engine := createTestEngine(t)

	tests := []struct {
		name   string
		change func(*retrieval.AdaptiveSearchOptions)
	}{
		{
			name: "InvalidMode",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Mode = "invalid"
			},
		},
		{
			name: "InvalidRank",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Rank = "invalid"
			},
		},
		{
			name: "InvalidLimit",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Limit = 0
			},
		},
		{
			name: "InvalidStrategy",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Strategy = "invalid"
			},
		},
		{
			name: "PruningWithAND",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Mode = "and"
				opts.Strategy = retrieval.StrategyWAND
				opts.RequireExactCount = false
			},
		},
		{
			name: "PruningWithExactCount",
			change: func(opts *retrieval.AdaptiveSearchOptions) {
				opts.Mode = "or"
				opts.Strategy = retrieval.StrategyBlockMax
				opts.RequireExactCount = true
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := retrieval.DefaultAdaptiveSearchOptions()
			tc.change(&opts)

			_, err := engine.Search("go", "en", opts)

			if err == nil {
				t.Fatal("expected invalid options error")
			}
		})
	}
}

func TestEngineSearchStrategies(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.Limit = 2
	opts.Strategy = retrieval.StrategyReference

	expected, err := engine.Search(
		"go fast",
		"en",
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	strategies := []retrieval.RetrievalStrategy{
		retrieval.StrategyAuto,
		retrieval.StrategyDAAT,
		retrieval.StrategyMaxScore,
		retrieval.StrategyWAND,
		retrieval.StrategyBlockMax,
	}

	for _, strategy := range strategies {
		t.Run(string(strategy), func(t *testing.T) {
			options := opts
			options.Strategy = strategy
			options.RequireExactCount = false

			actual, err := engine.Search(
				"go fast",
				"en",
				options,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(
				expected.Results,
				actual.Results,
			) {
				t.Fatalf(
					"result mismatch: expected %v, got %v",
					expected.Results,
					actual.Results,
				)
			}
		})
	}
}

func withoutTimings(response SearchResponse) SearchResponse {
	response.Timings = SearchTimings{}
	return response
}

func TestEngineSearchConcurrent(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.DefaultAdaptiveSearchOptions()
	opts.Mode = "or"

	queries := []string{
		"go",
		"rust",
		"fast",
		"go fast",
		"rust fast",
		"nonexistentterm",
	}

	expected := make([]SearchResponse, len(queries))

	for i, query := range queries {
		response, err := engine.Search(query, "en", opts)
		if err != nil {
			t.Fatal(err)
		}

		expected[i] = withoutTimings(response)
	}

	const workers = 32
	const iterations = 100

	var wg sync.WaitGroup

	errors := make(chan error, workers)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				q := (id + i) % len(queries)

				actual, err := engine.Search(
					queries[q],
					"en",
					opts,
				)

				if err != nil {
					errors <- err
					return
				}

				if !reflect.DeepEqual(
					expected[q],
					withoutTimings(actual),
				) {
					errors <- fmt.Errorf(
						"worker %d: result mismatch for %q",
						id,
						queries[q],
					)

					return
				}
			}
		}(worker)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}
}

func TestEngineSearchResultIsolation(t *testing.T) {
	engine := createTestEngine(t)
	opts := retrieval.DefaultAdaptiveSearchOptions()

	expected, err := engine.Search("go", "en", opts)
	if err != nil {
		t.Fatal(err)
	}

	first, err := engine.Search("go", "en", opts)
	if err != nil {
		t.Fatal(err)
	}

	first.Results[0].Score = -100
	first.Results[0].Title = "corrupted"
	first.Terms[0] = "corrupted"

	second, err := engine.Search("go", "en", opts)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		withoutTimings(expected),
		withoutTimings(second),
	) {
		t.Fatal("response mutation affected subsequent search")
	}
}

func loadBenchmarkEngine(b *testing.B) *Engine {
	b.Helper()

	path := filepath.Join(
		"..", "..", "..",
		"data", "index", "ag-news.sgidx",
	)

	engine, _, err := LoadEngine(
		path,
		DefaultEngineConfig(),
	)

	if err != nil {
		b.Fatal(err)
	}

	return engine
}

func BenchmarkEngineSearch(b *testing.B) {
	engine := loadBenchmarkEngine(b)

	queries := []string{
		"new york",
		"market",
		"stock market",
		"united states",
		"technology",
	}

	for _, query := range queries {
		b.Run(query, func(b *testing.B) {
			opts := retrieval.DefaultAdaptiveSearchOptions()

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if _, err := engine.Search(
					query,
					"en",
					opts,
				); err != nil {
					b.Fatal(err)
				}
			}

			b.StopTimer()

			b.ReportMetric(
				float64(b.N)/b.Elapsed().Seconds(),
				"queries/sec",
			)
		})
	}
}

func BenchmarkEngineSearchParallel(b *testing.B) {
	engine := loadBenchmarkEngine(b)

	for _, exact := range []bool{true, false} {
		b.Run(
			fmt.Sprintf("ExactCount=%t", exact),
			func(b *testing.B) {
				opts := retrieval.DefaultAdaptiveSearchOptions()
				opts.Mode = "or"
				opts.RequireExactCount = exact

				queries := []string{
					"new york",
					"market",
					"stock market",
					"united states",
					"technology",
				}

				b.ReportAllocs()
				b.ResetTimer()

				b.RunParallel(func(pb *testing.PB) {
					i := 0

					for pb.Next() {
						query := queries[i%len(queries)]
						i++

						if _, err := engine.Search(
							query,
							"en",
							opts,
						); err != nil {
							b.Error(err)
							return
						}
					}
				})

				b.StopTimer()

				b.ReportMetric(
					float64(b.N)/b.Elapsed().Seconds(),
					"queries/sec",
				)
			},
		)
	}
}
