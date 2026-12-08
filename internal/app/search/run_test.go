package search

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
)

func captureOutput(t *testing.T, fn func() error) (string, error) {
	t.Helper()

	original := os.Stdout

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	os.Stdout = writer

	defer func() {
		os.Stdout = original
		writer.Close()
		reader.Close()
	}()

	type captureResult struct {
		output []byte
		err    error
	}

	done := make(chan captureResult, 1)

	go func() {
		output, err := io.ReadAll(reader)

		done <- captureResult{
			output: output,
			err:    err,
		}
	}()

	runErr := fn()

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	os.Stdout = original

	result := <-done

	if result.err != nil {
		t.Fatal(result.err)
	}

	return string(result.output), runErr
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()

	search := retrieval.DefaultAdaptiveSearchOptions()
	bm25 := retrieval.DefaultBM25Config()
	planner := retrieval.DefaultPlannerConfig()

	if opts.Mode != search.Mode ||
		opts.Rank != search.Rank ||
		opts.Limit != search.Limit ||
		opts.Strategy != string(search.Strategy) ||
		opts.RequireExactCount != search.RequireExactCount ||
		opts.K1 != bm25.K1 ||
		opts.B != bm25.B ||
		opts.BlockSize != planner.BlockSize {
		t.Fatal("incorrect default options")
	}
}

func TestRun(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	output, err := captureOutput(t, func() error {
		return Run(path, "go", "en", DefaultOptions())
	})

	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"SEARCH REPORT",
		"Query: go",
		"Terms: [go]",
		"Mode: and",
		"Ranking: bm25",
		"Index documents: 3",
		"Vocabulary: 4",
		"Found 2 matches",
		"Showing 2 results",
		"Go Performance",
		"Go Concurrency",
		"Index load:",
		"Initialization:",
		"Query analysis:",
		"Query execution:",
		"Result enrichment:",
		"Warm search:",
		"Total internal latency:",
	}

	for _, value := range expected {
		if !strings.Contains(output, value) {
			t.Errorf("missing output %q", value)
		}
	}
}

func TestRunGOB(t *testing.T) {
	path := createTestIndex(t, persistence.FormatGOB)

	output, err := captureOutput(t, func() error {
		return Run(path, "rust", "en", DefaultOptions())
	})

	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output, "Found 1 matches") {
		t.Fatal("incorrect match count")
	}

	if !strings.Contains(output, "Rust Performance") {
		t.Fatal("missing result")
	}
}

func TestRunStrategies(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	strategies := []string{
		"auto",
		"reference",
		"daat",
		"maxscore",
		"wand",
		"blockmax",
	}

	for _, strategy := range strategies {
		t.Run(strategy, func(t *testing.T) {
			opts := DefaultOptions()

			opts.Mode = "or"
			opts.Strategy = strategy
			opts.RequireExactCount = false
			opts.Limit = 2

			output, err := captureOutput(t, func() error {
				return Run(path, "go fast", "en", opts)
			})

			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(output, "Showing 2 results") {
				t.Fatal("incorrect result count")
			}

			if strategy != "auto" &&
				!strings.Contains(output, "Strategy: "+strategy) {
				t.Fatal("incorrect retrieval strategy")
			}
		})
	}
}

func TestRunRankingModes(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	for _, rank := range []string{
		"bm25",
		"tfidf",
		"boolean",
	} {
		t.Run(rank, func(t *testing.T) {
			opts := DefaultOptions()
			opts.Rank = rank

			output, err := captureOutput(t, func() error {
				return Run(path, "go", "en", opts)
			})

			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(output, "Ranking: "+rank) {
				t.Fatal("incorrect ranking mode")
			}

			if !strings.Contains(output, "Found 2 matches") {
				t.Fatal("incorrect match count")
			}
		})
	}
}

func TestRunMissingTerms(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	output, err := captureOutput(t, func() error {
		return Run(
			path,
			"nonexistentterm",
			"en",
			DefaultOptions(),
		)
	})

	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output, "Found 0 matches") {
		t.Fatal("incorrect match count")
	}

	if !strings.Contains(output, "Showing 0 results") {
		t.Fatal("incorrect result count")
	}
}

func TestRunEmptyQuery(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	err := Run(path, "", "en", DefaultOptions())

	if err == nil {
		t.Fatal("expected empty query error")
	}
}

func TestRunInvalidPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sgidx")

	err := Run(path, "go", "en", DefaultOptions())

	if err == nil {
		t.Fatal("expected loading error")
	}
}

func TestRunInvalidOptions(t *testing.T) {
	path := createTestIndex(t, persistence.FormatSGIDX)

	tests := []struct {
		name   string
		change func(*Options)
	}{
		{
			name: "Mode",
			change: func(opts *Options) {
				opts.Mode = "invalid"
			},
		},
		{
			name: "Rank",
			change: func(opts *Options) {
				opts.Rank = "invalid"
			},
		},
		{
			name: "Limit",
			change: func(opts *Options) {
				opts.Limit = 0
			},
		},
		{
			name: "K1",
			change: func(opts *Options) {
				opts.K1 = -1
			},
		},
		{
			name: "B",
			change: func(opts *Options) {
				opts.B = 2
			},
		},
		{
			name: "BlockSize",
			change: func(opts *Options) {
				opts.BlockSize = 0
			},
		},
		{
			name: "Strategy",
			change: func(opts *Options) {
				opts.Strategy = "invalid"
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultOptions()
			tc.change(&opts)

			err := Run(path, "go", "en", opts)

			if err == nil {
				t.Fatal("expected invalid options error")
			}
		})
	}
}
