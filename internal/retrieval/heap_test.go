package retrieval

import (
	"math/rand"
	"reflect"
	"strconv"
	"testing"

	"search-engine/internal/index/indextest"
)

func verifyHeap(t testing.TB, h *resultHeap) {
	t.Helper()

	if len(h.items) > h.limit {
		t.Fatal("heap exceeded capacity")
	}

	for i := 1; i < len(h.items); i++ {
		parent := (i - 1) / 2

		if worseResult(h.items[i], h.items[parent]) {
			t.Fatalf("heap invariant violated at index %d", i)
		}
	}
}

func TestResultComparator(t *testing.T) {
	a := SearchResult{DocID: 1, Score: 10}
	b := SearchResult{DocID: 2, Score: 10}
	c := SearchResult{DocID: 3, Score: 20}

	if !betterResult(a, b) {
		t.Fatal("incorrect tie ordering")
	}

	if !betterResult(c, a) {
		t.Fatal("higher score should rank first")
	}

	if !worseResult(b, a) {
		t.Fatal("incorrect inverse comparison")
	}

	if betterResult(a, a) {
		t.Fatal("identical result considered better")
	}
}

func TestResultHeap(t *testing.T) {
	h := newResultHeap(3)

	inputs := []SearchResult{
		{DocID: 0, Score: 4.2},
		{DocID: 1, Score: 7.8},
		{DocID: 2, Score: 2.1},
		{DocID: 3, Score: 9.3},
		{DocID: 4, Score: 1.5},
		{DocID: 5, Score: 6.4},
		{DocID: 6, Score: 8.7},
		{DocID: 7, Score: 3.2},
	}

	for _, input := range inputs {
		h.Offer(input)
		verifyHeap(t, h)
	}

	expected := []SearchResult{
		{DocID: 3, Score: 9.3},
		{DocID: 6, Score: 8.7},
		{DocID: 1, Score: 7.8},
	}

	if !reflect.DeepEqual(h.Results(), expected) {
		t.Fatalf("unexpected results: %v", h.Results())
	}
}

func TestResultHeapTies(t *testing.T) {
	h := newResultHeap(3)

	for i := 10; i >= 0; i-- {
		h.Offer(SearchResult{
			DocID: uint32(i),
			Score: 5,
		})

		verifyHeap(t, h)
	}

	results := h.Results()

	for i, result := range results {
		if result.DocID != uint32(i) {
			t.Fatal("incorrect tie ordering")
		}
	}
}

func TestResultHeapZeroCapacity(t *testing.T) {
	for _, capacity := range []int{0, -1} {
		h := newResultHeap(capacity)

		h.Offer(SearchResult{
			DocID: 1,
			Score: 10,
		})

		if len(h.Results()) != 0 {
			t.Fatal("zero-capacity heap accepted a result")
		}
	}
}

func TestResultHeapResultsIsolation(t *testing.T) {
	h := newResultHeap(2)

	h.Offer(SearchResult{DocID: 1, Score: 2})
	h.Offer(SearchResult{DocID: 2, Score: 4})

	results := h.Results()
	results[0].Score = -100

	h.Offer(SearchResult{DocID: 3, Score: 8})

	verifyHeap(t, h)

	expected := []SearchResult{
		{DocID: 3, Score: 8},
		{DocID: 2, Score: 4},
	}

	if !reflect.DeepEqual(h.Results(), expected) {
		t.Fatal("result mutation affected heap")
	}
}

func TestTopKRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	for iteration := 0; iteration < 200; iteration++ {
		n := rng.Intn(1000) + 1

		scores := make(map[uint32]float64, n)
		full := make([]SearchResult, 0, n)

		for i := 0; i < n; i++ {
			score := float64(rng.Intn(200) - 100)

			result := SearchResult{
				DocID: uint32(i),
				Score: score,
			}

			scores[result.DocID] = score
			full = append(full, result)
		}

		sortSearchResults(full)

		for _, k := range []int{1, 3, 10, 50, n, n + 10} {
			end := k

			if end > len(full) {
				end = len(full)
			}

			expected := full[:end]
			actual := selectTopK(scores, k)

			if !reflect.DeepEqual(expected, actual) {
				t.Fatalf(
					"iteration %d, n=%d, k=%d",
					iteration,
					n,
					k,
				)
			}
		}
	}
}

func TestTopKEmpty(t *testing.T) {
	if len(selectTopK(nil, 10)) != 0 {
		t.Fatal("empty scores returned results")
	}

	scores := map[uint32]float64{0: 1}

	if len(selectTopK(scores, 0)) != 0 {
		t.Fatal("zero k returned results")
	}

	if len(selectTopK(scores, -1)) != 0 {
		t.Fatal("negative k returned results")
	}
}

func TestBM25TopKEquivalence(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	queries := [][]string{
		{"go"},
		{"go", "fast"},
		{"is"},
		{"go", "is", "fast"},
		{"go", "go"},
		{"missing"},
		nil,
	}

	for _, query := range queries {
		full := ranker.Search(query)

		for _, k := range []int{0, 1, 2, 3, 10} {
			end := k

			if end > len(full) {
				end = len(full)
			}

			actual := ranker.SearchTopK(query, k)
			expected := full[:end]

			if len(actual) == 0 && len(expected) == 0 {
				continue
			}

			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("query=%v k=%d", query, k)
			}
		}
	}
}

func TestTFIDFTopKEquivalence(t *testing.T) {
	idx := indextest.SmallIndex(t)

	queries := [][]string{
		{"go"},
		{"go", "fast"},
		{"is"},
		{"missing"},
		nil,
	}

	for _, query := range queries {
		full := SearchTFIDF(idx, query)

		for _, k := range []int{0, 1, 2, 3, 10} {
			end := k

			if end > len(full) {
				end = len(full)
			}

			expected := full[:end]
			actual := SearchTFIDFTopK(idx, query, k)

			if len(actual) == 0 && len(expected) == 0 {
				continue
			}

			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("query=%v k=%d", query, k)
			}
		}
	}
}

func BenchmarkTopKSelection(b *testing.B) {
	for _, n := range []int{1000, 10000, 60000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			rng := rand.New(rand.NewSource(42))
			scores := make(map[uint32]float64, n)

			for i := 0; i < n; i++ {
				scores[uint32(i)] = rng.Float64() * 100
			}

			b.Run("FullSort", func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					results := make(
						[]SearchResult,
						0,
						len(scores),
					)

					for docID, score := range scores {
						results = append(results, SearchResult{
							DocID: docID,
							Score: score,
						})
					}

					sortSearchResults(results)
				}
			})

			for _, k := range []int{10, 100} {
				b.Run("Top"+strconv.Itoa(k), func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()

					for i := 0; i < b.N; i++ {
						selectTopK(scores, k)
					}
				})
			}
		})
	}
}

func BenchmarkBM25TopK(b *testing.B) {
	ranker := newTestBM25Ranker(b)
	query := []string{"go", "fast"}

	b.ReportAllocs()

	for b.Loop() {
		ranker.SearchTopK(query, 2)
	}
}
