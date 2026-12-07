package retrieval

import (
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func assertBlockMaxEquivalent(
	t *testing.T,
	ranker *BlockMaxRanker,
	terms []string,
	k int,
) {
	t.Helper()

	expected, err := ranker.ranker.ExecuteReference(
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

	actual := ranker.SearchTopK(terms, k)

	if !reflect.DeepEqual(
		expected.Results,
		actual.Results,
	) {
		t.Fatalf(
			"block=%d terms=%v k=%d\nexpected=%+v\nactual=%+v\nstats=%+v",
			ranker.blockSize,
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
}

func TestBlockMaxConstruction(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := NewBlockMaxRanker(nil, 128); err == nil {
		t.Fatal("nil ranker accepted")
	}

	for _, size := range []int{-1, 0} {
		if _, err := NewBlockMaxRanker(ranker, size); err == nil {
			t.Fatal("invalid block size accepted")
		}
	}

	for _, size := range []int{1, 2, 4, 8, 128} {
		bmw, err := NewBlockMaxRanker(
			ranker,
			size,
		)

		if err != nil {
			t.Fatal(err)
		}

		if bmw.BlockSize() != size {
			t.Fatal("incorrect block size")
		}

		expected := 0

		for _, postings := range ranker.index.Terms() {
			if postings.Len() > 0 {
				expected += 1 + (postings.Len()-1)/size
			}
		}

		if bmw.BlockCount() != expected {
			t.Fatalf(
				"expected %d blocks, got %d",
				expected,
				bmw.BlockCount(),
			)
		}
	}
}

func TestBlockMaxBounds(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, size := range []int{1, 2, 3, 8} {
		bmw, err := NewBlockMaxRanker(
			ranker,
			size,
		)

		if err != nil {
			t.Fatal(err)
		}

		for term, postings := range ranker.index.Terms() {
			weight := BM25IDF(
				ranker.documentCount,
				postings.Len(),
			) * (ranker.config.K1 + 1)

			for i := 0; i < postings.Len(); i++ {
				posting := postings.At(i)
				block := bmw.blocks[term][i/size]

				score := ranker.scorePosting(
					posting,
					weight,
				)

				if score > block.upper {
					t.Fatal("unsafe block upper bound")
				}

				end := min(
					(i/size+1)*size,
					postings.Len(),
				)

				if block.lastDoc != postings.At(end-1).DocID {
					t.Fatal("incorrect block boundary")
				}
			}
		}
	}
}

func TestBlockMaxEquivalence(t *testing.T) {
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

	for _, size := range []int{1, 2, 3, 4, 8, 32, 128} {
		bmw, err := NewBlockMaxRanker(
			ranker,
			size,
		)

		if err != nil {
			t.Fatal(err)
		}

		for _, terms := range queries {
			for _, k := range []int{1, 2, 3, 10, 100} {
				assertBlockMaxEquivalent(
					t,
					bmw,
					terms,
					k,
				)
			}
		}
	}
}

func TestBlockMaxEmpty(t *testing.T) {
	ranker, err := NewBM25Ranker(
		index.New(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	bmw, err := NewBlockMaxRanker(
		ranker,
		DefaultBlockSize,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertBlockMaxEquivalent(
		t,
		bmw,
		[]string{"go"},
		10,
	)
}

func TestBlockMaxInvalidLimit(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	bmw, err := NewBlockMaxRanker(
		ranker,
		128,
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, k := range []int{-10, -1, 0} {
		response := bmw.SearchTopK(
			[]string{"go"},
			k,
		)

		if len(response.Results) != 0 {
			t.Fatal("invalid limit produced results")
		}
	}
}

func TestBlockMaxPruning(t *testing.T) {
	const n = 10000

	fixture := &indexFixture{
		documents: make([]index.Document, n),
		terms:     make(map[string][]index.Posting),
	}

	for i := range fixture.documents {
		fixture.documents[i].Length = 100

		frequency := uint32(1)

		if i < 128 {
			frequency = 100
		}

		fixture.terms["common"] = append(
			fixture.terms["common"],
			index.Posting{
				DocID:     uint32(i),
				Frequency: frequency,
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

	bmw, err := NewBlockMaxRanker(
		ranker,
		128,
	)

	if err != nil {
		t.Fatal(err)
	}

	terms := []string{"common"}

	assertBlockMaxEquivalent(
		t,
		bmw,
		terms,
		10,
	)

	response := bmw.SearchTopK(terms, 10)

	if response.Stats.DocumentsScored >= n {
		t.Fatal("block pruning failed")
	}

	if response.Stats.RangesSkipped == 0 {
		t.Fatal("no ranges skipped")
	}

	if response.Stats.BlocksSkipped == 0 {
		t.Fatal("no block boundaries skipped")
	}

	t.Logf(
		"scored=%d ranges=%d blocks=%d postings=%d",
		response.Stats.DocumentsScored,
		response.Stats.RangesSkipped,
		response.Stats.BlocksSkipped,
		response.Stats.PostingsSkipped,
	)
}

func TestBlockMaxTies(t *testing.T) {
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

	for _, size := range []int{1, 2, 128} {
		bmw, err := NewBlockMaxRanker(
			ranker,
			size,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertBlockMaxEquivalent(
			t,
			bmw,
			[]string{"go", "rust"},
			2,
		)
	}
}

func TestBlockMaxRandomized(t *testing.T) {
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

	sizes := []int{1, 4, 16, 32, 64, 128, 256}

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

		bmw, err := NewBlockMaxRanker(
			ranker,
			sizes[trial%len(sizes)],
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

			assertBlockMaxEquivalent(
				t,
				bmw,
				terms,
				k,
			)
		}
	}
}

func TestBlockMaxConcurrent(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	bmw, err := NewBlockMaxRanker(
		ranker,
		2,
	)

	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 32; i++ {
		t.Run("Worker", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				assertBlockMaxEquivalent(
					t,
					bmw,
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
