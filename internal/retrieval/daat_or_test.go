package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func assertORDAATEquivalent(
	t *testing.T,
	ranker *BM25Ranker,
	terms []string,
	k int,
) {
	t.Helper()

	opts := SearchOptions{
		Mode:  "or",
		Rank:  "bm25",
		Limit: k,
	}

	expected, err := ranker.ExecuteReference(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	actual, err := ranker.Execute(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf(
			"terms=%v k=%d\nexpected=%+v\nactual=%+v",
			terms,
			k,
			expected,
			actual,
		)
	}
}

func TestDAATORReferenceEquivalence(t *testing.T) {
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
		{"go", "search"},
		{"search", "go"},
		{"go", "search", "engine"},
		{"engine", "search", "go"},
		{"go", "go", "search"},
		{"go", "", "search"},
		{"go", "rust"},
		{"go", "missing"},
		{"missing", "go"},
		{"missing", "unknown"},
		{"missing"},
	}

	for _, terms := range queries {
		for _, k := range []int{1, 2, 3, 10, 100} {
			assertORDAATEquivalent(t, ranker, terms, k)
		}
	}
}

func TestDAATOREmptyIndex(t *testing.T) {
	ranker, err := NewBM25Ranker(
		index.New(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertORDAATEquivalent(
		t,
		ranker,
		[]string{"go", "search"},
		10,
	)
}

func TestDAATORTies(t *testing.T) {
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
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertORDAATEquivalent(
		t,
		ranker,
		[]string{"go", "rust"},
		2,
	)

	response, err := ranker.Execute(
		[]string{"go", "rust"},
		SearchOptions{
			Mode:  "or",
			Rank:  "bm25",
			Limit: 2,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 4 {
		t.Fatal("incorrect match count")
	}

	if len(response.Results) != 2 {
		t.Fatal("incorrect result count")
	}

	if response.Results[0].DocID != 0 ||
		response.Results[1].DocID != 1 {
		t.Fatal("incorrect tie ordering")
	}
}

func TestDAATORRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	vocabulary := []string{
		"go", "rust", "search", "engine",
		"network", "index", "database", "query",
	}

	configs := []BM25Config{
		DefaultBM25Config(),
		{K1: 0, B: 0},
		{K1: 1.2, B: 0},
		{K1: 1.2, B: 1},
		{K1: 2.5, B: 0.5},
	}

	for trial := 0; trial < 500; trial++ {
		n := rng.Intn(300) + 1

		fixture := &indexFixture{
			documents: make([]index.Document, n),
			terms:     make(map[string][]index.Posting),
		}

		for docID := 0; docID < n; docID++ {
			fixture.documents[docID].Length =
				uint32(rng.Intn(500) + 50)

			for _, term := range vocabulary {
				if rng.Intn(100) < 40 {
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

		for query := 0; query < 20; query++ {
			terms := make([]string, rng.Intn(8)+1)

			for i := range terms {
				if rng.Intn(10) == 0 {
					terms[i] = "missing"
				} else {
					terms[i] = vocabulary[rng.Intn(len(vocabulary))]
				}
			}

			k := rng.Intn(100) + 1

			assertORDAATEquivalent(t, ranker, terms, k)
		}
	}
}
