package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func assertMaxScoreEquivalent(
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

	actual := ranker.SearchTopKMaxScore(terms, k)

	if !reflect.DeepEqual(expected.Results, actual.Results) {
		t.Fatalf(
			"terms=%v k=%d\nexpected=%+v\nactual=%+v\nstats=%+v",
			terms,
			k,
			expected.Results,
			actual.Results,
			actual.Stats,
		)
	}

	if actual.Stats.DocumentsScored+
		actual.Stats.CandidatesPruned !=
		actual.Stats.CandidatesGenerated {
		t.Fatal("inconsistent retrieval statistics")
	}

	if actual.Stats.CandidatesGenerated > expected.TotalMatches {
		t.Fatal("generated too many candidates")
	}
}

func TestMaxScoreEquivalence(t *testing.T) {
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
			assertMaxScoreEquivalent(t, ranker, terms, k)
		}
	}
}

func TestMaxScoreEmpty(t *testing.T) {
	ranker, err := NewBM25Ranker(
		index.New(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertMaxScoreEquivalent(
		t,
		ranker,
		[]string{"go"},
		10,
	)
}

func TestMaxScoreInvalidLimit(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, k := range []int{-10, -1, 0} {
		response := ranker.SearchTopKMaxScore(
			[]string{"go"},
			k,
		)

		if len(response.Results) != 0 {
			t.Fatal("invalid limit produced results")
		}
	}
}

func TestMaxScoreThreshold(t *testing.T) {
	h := newResultHeap(2)

	if _, full := h.Threshold(); full {
		t.Fatal("empty heap reported a threshold")
	}

	h.Offer(SearchResult{DocID: 1, Score: 2})

	if _, full := h.Threshold(); full {
		t.Fatal("partially filled heap reported a threshold")
	}

	h.Offer(SearchResult{DocID: 2, Score: 4})

	score, full := h.Threshold()

	if !full || score != 2 {
		t.Fatal("incorrect threshold")
	}

	h.Offer(SearchResult{DocID: 3, Score: 6})

	score, full = h.Threshold()

	if !full || score != 4 {
		t.Fatal("threshold was not updated")
	}
}

func TestMaxScoreTies(t *testing.T) {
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

	assertMaxScoreEquivalent(
		t,
		ranker,
		[]string{"go", "rust"},
		2,
	)
}

func TestMaxScorePruning(t *testing.T) {
	const n = 1000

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

	for i := 0; i < 10; i++ {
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

	assertMaxScoreEquivalent(t, ranker, terms, 5)

	response := ranker.SearchTopKMaxScore(terms, 5)

	if response.Stats.DocumentsScored >= n {
		t.Fatal("MaxScore failed to eliminate evaluations")
	}

	t.Logf(
		"generated=%d scored=%d rejected=%d",
		response.Stats.CandidatesGenerated,
		response.Stats.DocumentsScored,
		response.Stats.CandidatesPruned,
	)
}

func TestMaxScoreRandomized(t *testing.T) {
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

		densities := make([]int, len(vocabulary))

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
			terms := make([]string, rng.Intn(8)+1)

			for i := range terms {
				if rng.Intn(10) == 0 {
					terms[i] = "missing"
				} else {
					terms[i] = vocabulary[rng.Intn(len(vocabulary))]
				}
			}

			k := rng.Intn(50) + 1

			assertMaxScoreEquivalent(
				t,
				ranker,
				terms,
				k,
			)
		}
	}
}

func BenchmarkMaxScore(b *testing.B) {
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
		{"SingleCommon", []string{"common"}},
		{"CommonFrequent", []string{"common", "frequent"}},
		{"CommonRare", []string{"common", "rare"}},
		{"ThreeTerms", []string{"common", "frequent", "medium"}},
		{"FourTerms", []string{"common", "frequent", "medium", "rare"}},
		{"MissingTerm", []string{"common", "missing"}},
	}

	opts := SearchOptions{
		Mode:  "or",
		Rank:  "bm25",
		Limit: 10,
	}

	for _, tc := range cases {
		reference, err := ranker.ExecuteReference(
			tc.terms,
			opts,
		)

		if err != nil {
			b.Fatal(err)
		}

		optimized := ranker.SearchTopKMaxScore(
			tc.terms,
			opts.Limit,
		)

		if !reflect.DeepEqual(
			reference.Results,
			optimized.Results,
		) {
			b.Fatalf("%s: ranking mismatch", tc.name)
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

				daatBenchmarkSink = response
			}

			b.StopTimer()

			b.ReportMetric(
				float64(reference.TotalMatches),
				"scored/op",
			)
		})

		b.Run(tc.name+"/MaxScore", func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				maxScoreBenchmarkSink =
					ranker.SearchTopKMaxScore(
						tc.terms,
						opts.Limit,
					)
			}

			b.StopTimer()

			stats := optimized.Stats

			b.ReportMetric(
				float64(stats.DocumentsScored),
				"scored/op",
			)

			b.ReportMetric(
				float64(stats.CandidatesGenerated),
				"candidates/op",
			)

			b.ReportMetric(
				float64(stats.CandidatesPruned),
				"rejected/op",
			)

			if reference.TotalMatches > 0 {
				pruning := 100 * (1 - float64(stats.DocumentsScored)/
					float64(reference.TotalMatches))

				b.ReportMetric(
					pruning,
					"pruned-%",
				)
			}
		})
	}
}

var maxScoreBenchmarkSink MaxScoreResponse
