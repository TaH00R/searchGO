package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func daatTestIndex() *index.InvertedIndex {
	return (&indexFixture{
		documents: []index.Document{
			{Length: 10},
			{Length: 15},
			{Length: 20},
			{Length: 12},
			{Length: 30},
			{Length: 8},
		},
		terms: map[string][]index.Posting{
			"go": {
				{DocID: 0, Frequency: 2},
				{DocID: 1, Frequency: 1},
				{DocID: 3, Frequency: 3},
				{DocID: 5, Frequency: 1},
			},
			"search": {
				{DocID: 0, Frequency: 1},
				{DocID: 2, Frequency: 2},
				{DocID: 3, Frequency: 1},
				{DocID: 5, Frequency: 2},
			},
			"engine": {
				{DocID: 0, Frequency: 1},
				{DocID: 3, Frequency: 2},
			},
			"rust": {
				{DocID: 4, Frequency: 2},
			},
		},
	}).build()
}

func assertDAATEquivalent(
	t *testing.T,
	ranker *BM25Ranker,
	terms []string,
	k int,
) {
	t.Helper()

	opts := SearchOptions{
		Mode:  "and",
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

func TestDAATANDEquivalence(t *testing.T) {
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
		{"missing"},
	}

	for _, terms := range queries {
		for _, k := range []int{1, 2, 3, 10, 100} {
			assertDAATEquivalent(t, ranker, terms, k)
		}
	}
}

func TestDAATANDEmptyIndex(t *testing.T) {
	ranker, err := NewBM25Ranker(
		index.New(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertDAATEquivalent(
		t,
		ranker,
		[]string{"go"},
		10,
	)
}

func TestDAATANDTies(t *testing.T) {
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
				{DocID: 1, Frequency: 1},
				{DocID: 2, Frequency: 1},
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

	assertDAATEquivalent(
		t,
		ranker,
		[]string{"go"},
		2,
	)

	response, err := ranker.Execute(
		[]string{"go"},
		SearchOptions{
			Mode:  "and",
			Rank:  "bm25",
			Limit: 2,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 4 {
		t.Fatalf(
			"expected 4 matches, got %d",
			response.TotalMatches,
		)
	}

	if len(response.Results) != 2 {
		t.Fatalf(
			"expected 2 results, got %d",
			len(response.Results),
		)
	}

	if response.Results[0].DocID != 0 ||
		response.Results[1].DocID != 1 {
		t.Fatal("incorrect tie ordering")
	}
}

func TestDAATANDRandomized(t *testing.T) {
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
			terms := make([]string, rng.Intn(6)+1)

			for i := range terms {
				terms[i] = vocabulary[rng.Intn(len(vocabulary))]
			}

			k := rng.Intn(100) + 1

			assertDAATEquivalent(
				t,
				ranker,
				terms,
				k,
			)
		}
	}
}

func BenchmarkDAAT(b *testing.B) {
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

	ranker, err := NewBM25Ranker(
		fixture.build(),
		DefaultBM25Config(),
	)

	if err != nil {
		b.Fatal(err)
	}

	cases := []struct {
		name  string
		terms []string
	}{
		{
			name:  "SingleCommon",
			terms: []string{"common"},
		},
		{
			name:  "CommonFrequent",
			terms: []string{"common", "frequent"},
		},
		{
			name:  "CommonRare",
			terms: []string{"common", "rare"},
		},
		{
			name:  "ThreeTerms",
			terms: []string{"common", "frequent", "medium"},
		},
		{
			name: "FourTerms",
			terms: []string{
				"common",
				"frequent",
				"medium",
				"rare",
			},
		},
		{
			name:  "MissingTerm",
			terms: []string{"common", "missing"},
		},
	}

	for _, mode := range []string{"and", "or"} {
		opts := DefaultSearchOptions()
		opts.Mode = mode
		opts.Rank = "bm25"

		for _, tc := range cases {
			b.Run(
				mode+"/"+tc.name+"/Reference",
				func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()

					for i := 0; i < b.N; i++ {
						response, err := ranker.ExecuteReference(
							tc.terms,
							opts,
						)

						if err != nil {
							b.Fatal(err)
						}

						daatBenchmarkSink = response
					}
				},
			)

			b.Run(
				mode+"/"+tc.name+"/DAAT",
				func(b *testing.B) {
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

						daatBenchmarkSink = response
					}
				},
			)
		}
	}
}

var daatBenchmarkSink SearchResponse
