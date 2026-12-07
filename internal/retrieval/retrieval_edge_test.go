package retrieval

import (
	"math"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func TestRetrievalZeroAverageLength(t *testing.T) {
	fixture := &indexFixture{
		documents: []index.Document{
			{Length: 0},
			{Length: 0},
		},
		terms: map[string][]index.Posting{
			"go": {
				{DocID: 0, Frequency: 1},
				{DocID: 1, Frequency: 1},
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

	bmw, err := NewBlockMaxRanker(ranker, 16)

	if err != nil {
		t.Fatal(err)
	}

	if bmw.safe {
		t.Fatal("zero-length corpus marked safe")
	}

	adaptive, err := NewAdaptiveRanker(
		ranker,
		DefaultPlannerConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	terms := []string{"go"}

	assertMaxScoreEquivalent(t, ranker, terms, 10)
	assertWANDEquivalent(t, ranker, terms, 10)
	assertBlockMaxEquivalent(t, bmw, terms, 10)

	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.RequireExactCount = false

	response, err := adaptive.Execute(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if response.Plan.Strategy != StrategyReference {
		t.Fatal("unsafe index did not select reference")
	}

	for _, strategy := range []RetrievalStrategy{
		StrategyMaxScore,
		StrategyWAND,
		StrategyBlockMax,
	} {
		opts.Strategy = strategy

		response, err := adaptive.Execute(terms, opts)

		if err != nil {
			t.Fatal(err)
		}

		if response.Plan.Strategy != StrategyReference {
			t.Fatal("unsafe override was not rejected")
		}
	}
}

func TestRetrievalNonFiniteBoundFallback(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	ranker.config.K1 = math.Inf(1)

	bmw, err := NewBlockMaxRanker(ranker, 16)

	if err != nil {
		t.Fatal(err)
	}

	if bmw.safe {
		t.Fatal("infinite bound marked safe")
	}

	terms := []string{"go", "search"}

	expected := ranker.executeORDAAT(terms, 10)

	maxscore := ranker.SearchTopKMaxScore(terms, 10)
	wand := ranker.SearchTopKWAND(terms, 10)

	if !reflect.DeepEqual(expected.Results, maxscore.Results) {
		t.Fatal("MaxScore fallback mismatch")
	}

	if !reflect.DeepEqual(expected.Results, wand.Results) {
		t.Fatal("WAND fallback mismatch")
	}

	if maxscore.Stats.DocumentsScored != expected.TotalMatches {
		t.Fatal("incorrect MaxScore fallback statistics")
	}

	if wand.Stats.DocumentsScored != expected.TotalMatches {
		t.Fatal("incorrect WAND fallback statistics")
	}
}

func TestRetrievalInvalidBlockScore(t *testing.T) {
	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	ranker.normalization[0] = math.NaN()

	bmw, err := NewBlockMaxRanker(ranker, 16)

	if err != nil {
		t.Fatal(err)
	}

	if bmw.safe {
		t.Fatal("invalid block score marked safe")
	}
}

func TestVocabularySize(t *testing.T) {
	idx := index.New()

	if idx.VocabularySize() != 0 {
		t.Fatal("incorrect empty vocabulary size")
	}

	idx = daatTestIndex()

	if idx.VocabularySize() != 4 {
		t.Fatal("incorrect vocabulary size")
	}
}

func TestWANDEmptyPivot(t *testing.T) {
	pivot, found := selectWANDPivot(
		nil,
		nil,
		0,
		false,
	)

	if found || pivot != 0 {
		t.Fatal("empty cursors produced pivot")
	}
}

func TestBlockMaxAdvanceMaximumDocID(t *testing.T) {
	bmw := &BlockMaxRanker{
		blockSize: 2,
	}

	iterators := []weightedIterator{
		{
			iterator: newTestPostingIterator(
				[]index.Posting{
					{DocID: 1, Frequency: 1},
					{DocID: 10, Frequency: 1},
					{DocID: ^uint32(0), Frequency: 1},
				},
			),
		},
	}

	stats := BlockMaxStats{}

	bmw.advance(
		iterators,
		^uint32(0),
		true,
		&stats,
	)

	if iterators[0].iterator.Valid() {
		t.Fatal("iterator was not exhausted")
	}

	if stats.PostingsSkipped != 3 {
		t.Fatal("incorrect skipped postings")
	}
}

func TestPlannerAdditionalSelections(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.RequireExactCount = false

	cases := []struct {
		features QueryFeatures
		expected RetrievalStrategy
	}{
		{
			QueryFeatures{
				ActiveTerms:   1,
				TotalPostings: 5000,
				MinDF:         5000,
				MaxDF:         5000,
				DFRatio:       1,
				MaxDensity:    0.0833,
			},
			StrategyDAAT,
		},
		{
			QueryFeatures{
				ActiveTerms:   2,
				TotalPostings: 6000,
				MinDF:         2500,
				MaxDF:         3500,
				DFRatio:       1.4,
				MaxDensity:    0.0583,
			},
			StrategyDAAT,
		},
	}

	for _, tc := range cases {
		plan := r.selectStrategy(
			tc.features,
			opts,
		)

		if plan.Strategy != tc.expected {
			t.Fatalf(
				"expected %s, got %s",
				tc.expected,
				plan.Strategy,
			)
		}
	}
}

func TestPlannerNonBM25Execution(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		daatTestIndex(),
	)

	for _, rank := range []string{"tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			opts := DefaultAdaptiveSearchOptions()
			opts.Rank = rank
			opts.Mode = mode

			terms := []string{"go", "search"}

			expected, err := r.ranker.ExecuteReference(
				terms,
				opts.SearchOptions,
			)

			if err != nil {
				t.Fatal(err)
			}

			actual, err := r.Execute(terms, opts)

			if err != nil {
				t.Fatal(err)
			}

			if actual.Plan.Strategy != StrategyReference {
				t.Fatal("incorrect retrieval strategy")
			}

			if !reflect.DeepEqual(
				expected.Results,
				actual.Results,
			) {
				t.Fatal("ranking mismatch")
			}

			if !actual.TotalMatchesExact ||
				actual.TotalMatches != expected.TotalMatches {
				t.Fatal("match count mismatch")
			}
		}
	}
}
