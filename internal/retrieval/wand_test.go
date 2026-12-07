package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func assertWANDEquivalent(
	t *testing.T,
	ranker *BM25Ranker,
	terms []string,
	k int,
) {
	t.Helper()

	expected, err := ranker.ExecuteReference(
		terms,
		SearchOptions{
			Mode:  "or",
			Rank:  "bm25",
			Limit: k,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	actual := ranker.SearchTopKWAND(terms, k)

	if !reflect.DeepEqual(
		expected.Results,
		actual.Results,
	) {
		t.Fatalf(
			"terms=%v k=%d\nexpected=%+v\nactual=%+v\nstats=%+v",
			terms,
			k,
			expected.Results,
			actual.Results,
			actual.Stats,
		)
	}

	if actual.Stats.DocumentsScored >
		expected.TotalMatches {
		t.Fatal("scored too many documents")
	}

	if actual.Stats.CandidatesGenerated !=
		actual.Stats.DocumentsScored {
		t.Fatal("inconsistent candidate statistics")
	}
}

func TestWANDEquivalence(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	queries := [][]string{
		nil,
		{},
		{""},
		{"go"},
		{"search"},
		{"engine"},
		{"rust"},
		{"go", "search"},
		{"search", "go"},
		{"go", "search", "engine"},
		{"engine", "search", "go"},
		{"go", "go", "search"},
		{"go", "", "search"},
		{"go", "rust"},
		{"go", "missing"},
		{"missing"},
		{"missing", "unknown"},
	}

	for _, terms := range queries {
		for _, k := range []int{1, 2, 3, 10, 100} {
			assertWANDEquivalent(
				t,
				ranker,
				terms,
				k,
			)
		}
	}
}

func TestWANDEmpty(t *testing.T) {
	ranker, err := NewBM25Ranker(
		index.New(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertWANDEquivalent(
		t,
		ranker,
		[]string{"go"},
		10,
	)
}

func TestWANDInvalidLimit(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, k := range []int{-10, -1, 0} {
		response := ranker.SearchTopKWAND(
			[]string{"go"},
			k,
		)

		if len(response.Results) != 0 {
			t.Fatal("invalid limit produced results")
		}
	}
}

func TestWANDCursorOrdering(t *testing.T) {
	cursors := []wandCursor{
		{termIndex: 0, docID: 19},
		{termIndex: 1, docID: 2},
		{termIndex: 2, docID: 12},
		{termIndex: 3, docID: 2},
	}

	sortWANDCursors(cursors)

	expected := []wandCursor{
		{termIndex: 1, docID: 2},
		{termIndex: 3, docID: 2},
		{termIndex: 2, docID: 12},
		{termIndex: 0, docID: 19},
	}

	if !reflect.DeepEqual(cursors, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			cursors,
		)
	}
}

func TestWANDPivotSelection(t *testing.T) {
	iterators := []weightedIterator{
		{
			iterator: newTestPostingIterator(
				[]index.Posting{
					{DocID: 2, Frequency: 1},
				},
			),
			weight: 1.2,
		},
		{
			iterator: newTestPostingIterator(
				[]index.Posting{
					{DocID: 5, Frequency: 1},
				},
			),
			weight: 2.0,
		},
		{
			iterator: newTestPostingIterator(
				[]index.Posting{
					{DocID: 8, Frequency: 1},
				},
			),
			weight: 3.0,
		},
	}

	cursors := collectWANDCursors(
		iterators,
		nil,
	)

	cases := []struct {
		threshold float64
		full      bool
		expected  uint32
		found     bool
	}{
		{0, false, 2, true},
		{1, true, 2, true},
		{1.2, true, 2, true},
		{2, true, 5, true},
		{4.5, true, 8, true},
		{7, true, 0, false},
	}

	for _, tc := range cases {
		pivot, found := selectWANDPivot(
			iterators,
			cursors,
			tc.threshold,
			tc.full,
		)

		if pivot != tc.expected ||
			found != tc.found {
			t.Fatalf(
				"threshold=%f expected=%d/%v got=%d/%v",
				tc.threshold,
				tc.expected,
				tc.found,
				pivot,
				found,
			)
		}
	}
}

func TestWANDTies(t *testing.T) {
	fixture := &indexFixture{
		documents: []index.Document{
			{Length: 10},
			{Length: 10},
			{Length: 10},
			{Length: 10},
		},
		terms: map[string][]index.Posting{
			"go": {
				{DocID: 0, Frequency: 1},
				{DocID: 2, Frequency: 1},
			},
			"rust": {
				{DocID: 1, Frequency: 1},
				{DocID: 3, Frequency: 1},
			},
		},
	}

	ranker, err := NewBM25Ranker(
		fixture.build(),
		BM25Config{K1: 0, B: 0},
	)

	if err != nil {
		t.Fatal(err)
	}

	assertWANDEquivalent(
		t,
		ranker,
		[]string{"go", "rust"},
		2,
	)
}

func TestWANDPruning(t *testing.T) {
	const n = 10000

	fixture := &indexFixture{
		documents: make([]index.Document, n),
		terms:     make(map[string][]index.Posting),
	}

	for i := range fixture.documents {
		fixture.documents[i].Length = 100

		fixture.terms["common"] = append(
			fixture.terms["common"],
			index.Posting{
				DocID:     uint32(i),
				Frequency: 1,
			},
		)
	}

	for i := 0; i < n; i += 500 {
		fixture.terms["rare"] = append(
			fixture.terms["rare"],
			index.Posting{
				DocID:     uint32(i),
				Frequency: 10,
			},
		)
	}

	ranker, err := NewBM25Ranker(
		fixture.build(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	terms := []string{"common", "rare"}

	assertWANDEquivalent(t, ranker, terms, 5)

	response := ranker.SearchTopKWAND(
		terms,
		5,
	)

	if response.Stats.DocumentsScored >= n {
		t.Fatal("WAND failed to reduce evaluations")
	}

	if response.Stats.PostingsSkipped == 0 {
		t.Fatal("WAND failed to skip postings")
	}

	t.Logf(
		"scored=%d pivots=%d advances=%d skipped=%d",
		response.Stats.DocumentsScored,
		response.Stats.PivotSelections,
		response.Stats.IteratorAdvances,
		response.Stats.PostingsSkipped,
	)
}

func TestWANDRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	vocabulary := []string{
		"go",
		"rust",
		"search",
		"engine",
		"network",
		"index",
		"database",
		"query",
	}

	configs := []BM25Config{
		DefaultBM25Config(),
		{K1: 0, B: 0},
		{K1: 1.2, B: 0},
		{K1: 1.2, B: 1},
		{K1: 2.5, B: 0.5},
	}

	for trial := 0; trial < 500; trial++ {
		n := rng.Intn(500) + 1

		fixture := &indexFixture{
			documents: make([]index.Document, n),
			terms:     make(map[string][]index.Posting),
		}

		densities := make(
			[]int,
			len(vocabulary),
		)

		for i := range densities {
			densities[i] = rng.Intn(100) + 1
		}

		for docID := 0; docID < n; docID++ {
			fixture.documents[docID].Length =
				uint32(rng.Intn(500) + 100)

			for i, term := range vocabulary {
				if rng.Intn(100) < densities[i] {
					fixture.terms[term] = append(
						fixture.terms[term],
						index.Posting{
							DocID:     uint32(docID),
							Frequency: uint32(rng.Intn(10) + 1),
						},
					)
				}
			}
		}

		ranker, err := NewBM25Ranker(
			fixture.build(),
			configs[trial%len(configs)],
		)

		if err != nil {
			t.Fatal(err)
		}

		for q := 0; q < 20; q++ {
			terms := make(
				[]string,
				rng.Intn(8)+1,
			)

			for i := range terms {
				if rng.Intn(10) == 0 {
					terms[i] = "missing"
				} else {
					terms[i] = vocabulary[rng.Intn(len(vocabulary))]
				}
			}

			k := rng.Intn(50) + 1

			assertWANDEquivalent(
				t,
				ranker,
				terms,
				k,
			)
		}
	}
}

func TestWANDConcurrent(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 32; i++ {
		t.Run("Worker", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				assertWANDEquivalent(
					t,
					ranker,
					[]string{
						"go",
						"search",
						"engine",
					},
					2,
				)
			}
		})
	}
}
