package retrieval

import (
	"reflect"
	"sync"
	"testing"
)

func TestDefaultSearchOptions(t *testing.T) {
	opts := DefaultSearchOptions()

	if opts.Mode != "and" ||
		opts.Rank != "bm25" ||
		opts.Limit != 10 {
		t.Fatalf("unexpected defaults: %+v", opts)
	}

	if err := opts.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSearchOptionsValidation(t *testing.T) {
	for _, mode := range []string{"and", "or"} {
		for _, rank := range []string{"bm25", "tfidf", "boolean"} {
			opts := SearchOptions{
				Mode:  mode,
				Rank:  rank,
				Limit: 10,
			}

			if err := opts.Validate(); err != nil {
				t.Fatal(err)
			}
		}
	}

	invalid := []SearchOptions{
		{Mode: "invalid", Rank: "bm25", Limit: 10},
		{Mode: "and", Rank: "invalid", Limit: 10},
		{Mode: "and", Rank: "bm25", Limit: 0},
		{Mode: "and", Rank: "bm25", Limit: -1},
	}

	ranker := newTestBM25Ranker(t)

	for _, opts := range invalid {
		if opts.Validate() == nil {
			t.Fatalf("invalid options accepted: %+v", opts)
		}

		if _, err := ranker.Execute([]string{"go"}, opts); err == nil {
			t.Fatal("execute accepted invalid options")
		}
	}
}

func TestExecuteSearchModes(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			t.Run(rank+"/"+mode, func(t *testing.T) {
				response, err := ranker.Execute(
					[]string{"go", "fast"},
					SearchOptions{
						Mode:  mode,
						Rank:  rank,
						Limit: 10,
					},
				)

				if err != nil {
					t.Fatal(err)
				}

				expected := 3
				if mode == "and" {
					expected = 1
				}

				if response.TotalMatches != expected {
					t.Fatalf(
						"expected %d matches, got %d",
						expected,
						response.TotalMatches,
					)
				}

				if len(response.Results) != expected {
					t.Fatal("incorrect result count")
				}

				if response.Results[0].DocID != 0 {
					t.Fatal("unexpected first document")
				}
			})
		}
	}
}

func TestExecuteResultLimit(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		response, err := ranker.Execute(
			[]string{"go", "fast"},
			SearchOptions{
				Mode:  "or",
				Rank:  rank,
				Limit: 1,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if response.TotalMatches != 3 {
			t.Fatal("limit changed total match count")
		}

		if len(response.Results) != 1 {
			t.Fatal("result limit was not applied")
		}
	}
}

func TestExecuteMissingTerms(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			response, err := ranker.Execute(
				[]string{"go", "missing"},
				SearchOptions{
					Mode:  mode,
					Rank:  rank,
					Limit: 10,
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			expected := 0
			if mode == "or" {
				expected = 2
			}

			if response.TotalMatches != expected {
				t.Fatalf(
					"%s/%s: unexpected match count",
					rank,
					mode,
				)
			}
		}
	}
}

func TestExecuteEmptyQuery(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	for _, query := range [][]string{nil, {""}, {"", ""}} {
		response, err := ranker.Execute(
			query,
			DefaultSearchOptions(),
		)

		if err != nil {
			t.Fatal(err)
		}

		if response.TotalMatches != 0 ||
			len(response.Results) != 0 {
			t.Fatal("empty query returned results")
		}
	}
}

func TestExecuteRepeatedTerms(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		opts := SearchOptions{
			Mode:  "and",
			Rank:  rank,
			Limit: 10,
		}

		first, err := ranker.Execute([]string{"go"}, opts)
		if err != nil {
			t.Fatal(err)
		}

		second, err := ranker.Execute(
			[]string{"go", "", "go"},
			opts,
		)

		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(first, second) {
			t.Fatal("repeated terms changed results")
		}
	}
}

func TestExecuteReferenceEquivalence(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	queries := [][]string{
		{"go"},
		{"go", "fast"},
		{"go", "is", "fast"},
		{"rust", "go"},
		{"is"},
		{"missing"},
	}

	for _, query := range queries {
		for _, rank := range []string{"bm25", "tfidf"} {
			var full []SearchResult

			if rank == "bm25" {
				full = ranker.Search(query)
			} else {
				full = SearchTFIDF(ranker.index, query)
			}

			for _, mode := range []string{"and", "or"} {
				expected := full

				if mode == "and" {
					allowed := make(map[uint32]bool)

					for _, id := range ranker.index.SearchAND(query) {
						allowed[id] = true
					}

					expected = nil

					for _, result := range full {
						if allowed[result.DocID] {
							expected = append(expected, result)
						}
					}
				}

				for _, k := range []int{1, 2, 10} {
					response, err := ranker.Execute(
						query,
						SearchOptions{
							Mode:  mode,
							Rank:  rank,
							Limit: k,
						},
					)

					if err != nil {
						t.Fatal(err)
					}

					if response.TotalMatches != len(expected) {
						t.Fatal("incorrect total matches")
					}

					want := expected[:min(k, len(expected))]

					if len(want) == 0 &&
						len(response.Results) == 0 {
						continue
					}

					if !reflect.DeepEqual(response.Results, want) {
						t.Fatalf(
							"query=%v rank=%s mode=%s k=%d",
							query,
							rank,
							mode,
							k,
						)
					}
				}
			}
		}
	}
}

func TestExecuteConcurrent(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	opts := DefaultSearchOptions()
	query := []string{"go", "fast"}

	expected, err := ranker.Execute(query, opts)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 1000; j++ {
				actual, err := ranker.Execute(query, opts)

				if err != nil ||
					!reflect.DeepEqual(expected, actual) {
					t.Error("concurrent execution mismatch")
					return
				}
			}
		}()
	}

	wg.Wait()
}
