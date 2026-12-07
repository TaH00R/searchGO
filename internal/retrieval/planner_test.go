package retrieval

import (
	"math"
	"math/rand"
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func newTestAdaptiveRanker(
	t testing.TB,
	idx *index.InvertedIndex,
) *AdaptiveRanker {
	t.Helper()

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	adaptive, err := NewAdaptiveRanker(
		ranker,
		DefaultPlannerConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return adaptive
}

func TestPlannerConstruction(t *testing.T) {
	cfg := DefaultPlannerConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	if _, err := NewAdaptiveRanker(nil, cfg); err == nil {
		t.Fatal("nil ranker accepted")
	}

	ranker, err := NewBM25Ranker(
		daatTestIndex(),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	cfg.BlockSize = 0

	if _, err := NewAdaptiveRanker(ranker, cfg); err == nil {
		t.Fatal("invalid configuration accepted")
	}
}

func TestPlannerConfigValidation(t *testing.T) {
	cases := []func(*PlannerConfig){
		func(c *PlannerConfig) { c.BlockSize = 0 },
		func(c *PlannerConfig) { c.MinPostings = 0 },
		func(c *PlannerConfig) { c.LargeKFactor = 0 },
		func(c *PlannerConfig) { c.SingleTermDensity = -1 },
		func(c *PlannerConfig) { c.DensePairDensity = 2 },
		func(c *PlannerConfig) { c.WANDDensity = math.NaN() },
		func(c *PlannerConfig) { c.WANDRatio = 0 },
		func(c *PlannerConfig) { c.MaxScoreRatio = math.NaN() },
		func(c *PlannerConfig) { c.DensePairRatio = math.Inf(1) },
	}

	for i, modify := range cases {
		cfg := DefaultPlannerConfig()

		modify(&cfg)

		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid config %d accepted", i)
		}
	}
}

func TestPlannerFeatures(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		daatTestIndex(),
	)

	features := r.analyze(
		[]string{"go", "engine", "missing"},
	)

	if features.Terms != 3 ||
		features.ActiveTerms != 2 ||
		features.MissingTerms != 1 ||
		features.TotalPostings != 6 ||
		features.MinDF != 2 ||
		features.MaxDF != 4 ||
		features.DFRatio != 2 {
		t.Fatalf("incorrect features: %+v", features)
	}
}

func TestPlannerSelection(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	cases := []struct {
		name     string
		terms    []string
		expected RetrievalStrategy
	}{
		{
			"SingleCommon",
			[]string{"common"},
			StrategyBlockMax,
		},
		{
			"CommonFrequent",
			[]string{"common", "frequent"},
			StrategyBlockMax,
		},
		{
			"CommonRare",
			[]string{"common", "rare"},
			StrategyWAND,
		},
		{
			"ThreeTerms",
			[]string{"common", "frequent", "medium"},
			StrategyMaxScore,
		},
		{
			"FourTerms",
			[]string{"common", "frequent", "medium", "rare"},
			StrategyMaxScore,
		},
		{
			"MediumRare",
			[]string{"medium", "rare"},
			StrategyMaxScore,
		},
		{
			"FrequentRare",
			[]string{"frequent", "rare"},
			StrategyMaxScore,
		},
		{
			"Missing",
			[]string{"missing"},
			StrategyDAAT,
		},
		{
			"SingleRare",
			[]string{"rare"},
			StrategyDAAT,
		},
	}

	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.RequireExactCount = false

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := r.Plan(tc.terms, opts)

			if err != nil {
				t.Fatal(err)
			}

			if plan.Strategy != tc.expected {
				t.Fatalf(
					"expected %s, got %s: %s",
					tc.expected,
					plan.Strategy,
					plan.Reason,
				)
			}
		})
	}
}

func TestPlannerContracts(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	terms := []string{"common", "rare"}
	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"

	response, err := r.Execute(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if !response.TotalMatchesExact ||
		response.Plan.Strategy != StrategyDAAT {
		t.Fatal("exact-count contract violated")
	}

	opts.RequireExactCount = false

	response, err = r.Execute(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatchesExact ||
		response.TotalMatches != -1 {
		t.Fatal("pruned count incorrectly marked exact")
	}

	opts.Mode = "and"

	plan, err := r.Plan(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if plan.Strategy != StrategyDAAT {
		t.Fatal("AND query selected invalid strategy")
	}

	opts.Mode = "or"
	opts.Rank = "tfidf"

	plan, err = r.Plan(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if plan.Strategy != StrategyReference {
		t.Fatal("non-BM25 query selected invalid strategy")
	}

	opts.Rank = "bm25"
	opts.Limit = 60000

	plan, err = r.Plan(terms, opts)

	if err != nil {
		t.Fatal(err)
	}

	if plan.Strategy != StrategyDAAT {
		t.Fatal("large-K query selected pruning")
	}
}

func TestPlannerInvalidOptions(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		daatTestIndex(),
	)

	cases := []AdaptiveSearchOptions{
		{
			SearchOptions: SearchOptions{
				Mode: "invalid", Rank: "bm25", Limit: 10,
			},
		},
		{
			SearchOptions: SearchOptions{
				Mode: "or", Rank: "bm25", Limit: 0,
			},
		},
		{
			SearchOptions: SearchOptions{
				Mode: "or", Rank: "bm25", Limit: 10,
			},
			Strategy: "unknown",
		},
		{
			SearchOptions: SearchOptions{
				Mode: "and", Rank: "bm25", Limit: 10,
			},
			Strategy: StrategyWAND,
		},
		{
			SearchOptions: SearchOptions{
				Mode: "or", Rank: "tfidf", Limit: 10,
			},
			Strategy: StrategyDAAT,
		},
		{
			SearchOptions: SearchOptions{
				Mode: "or", Rank: "bm25", Limit: 10,
			},
			Strategy:          StrategyMaxScore,
			RequireExactCount: true,
		},
	}

	for i, opts := range cases {
		if _, err := r.Execute([]string{"go"}, opts); err == nil {
			t.Fatalf("invalid options %d accepted", i)
		}
	}
}

func TestPlannerAllStrategies(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	queries := [][]string{
		nil,
		{"common"},
		{"rare"},
		{"common", "frequent"},
		{"common", "rare"},
		{"common", "frequent", "medium", "rare"},
		{"medium", "rare"},
		{"common", "missing"},
		{"missing"},
		{"common", "common", "rare"},
	}

	strategies := []RetrievalStrategy{
		StrategyAuto,
		StrategyReference,
		StrategyDAAT,
		StrategyMaxScore,
		StrategyWAND,
		StrategyBlockMax,
	}

	for _, terms := range queries {
		for _, k := range []int{1, 10, 100, 1000} {
			opts := DefaultAdaptiveSearchOptions()
			opts.Mode = "or"
			opts.Limit = k
			opts.RequireExactCount = false

			expected, err := r.ranker.ExecuteReference(
				terms,
				opts.SearchOptions,
			)

			if err != nil {
				t.Fatal(err)
			}

			for _, strategy := range strategies {
				opts.Strategy = strategy

				actual, err := r.Execute(terms, opts)

				if err != nil {
					t.Fatal(err)
				}

				if !reflect.DeepEqual(
					expected.Results,
					actual.Results,
				) {
					t.Fatalf(
						"strategy=%s terms=%v k=%d",
						strategy,
						terms,
						k,
					)
				}

				if actual.TotalMatchesExact &&
					actual.TotalMatches != expected.TotalMatches {
					t.Fatal("incorrect exact match count")
				}

				if !actual.TotalMatchesExact &&
					actual.TotalMatches != -1 {
					t.Fatal("unavailable count not marked")
				}
			}
		}
	}
}

func TestPlannerRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	vocabulary := []string{
		"common",
		"frequent",
		"medium",
		"rare",
		"missing",
	}

	for trial := 0; trial < 250; trial++ {
		terms := make([]string, rng.Intn(8)+1)

		for i := range terms {
			terms[i] = vocabulary[rng.Intn(len(vocabulary))]
		}

		opts := DefaultAdaptiveSearchOptions()
		opts.Mode = "or"
		opts.Limit = rng.Intn(100) + 1
		opts.RequireExactCount = rng.Intn(2) == 0

		if rng.Intn(2) == 0 {
			opts.Mode = "and"
		}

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

		if !reflect.DeepEqual(
			expected.Results,
			actual.Results,
		) {
			t.Fatalf(
				"terms=%v plan=%+v",
				terms,
				actual.Plan,
			)
		}

		if opts.RequireExactCount &&
			!actual.TotalMatchesExact {
			t.Fatal("exact count unavailable")
		}

		if actual.TotalMatchesExact &&
			actual.TotalMatches != expected.TotalMatches {
			t.Fatal("incorrect count")
		}
	}
}

func TestPlannerConcurrent(t *testing.T) {
	r := newTestAdaptiveRanker(
		t,
		retrievalBenchmarkIndex(),
	)

	terms := []string{"common", "rare"}

	opts := DefaultAdaptiveSearchOptions()
	opts.Mode = "or"
	opts.RequireExactCount = false

	expected, err := r.ranker.ExecuteReference(
		terms,
		opts.SearchOptions,
	)

	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 32; i++ {
		t.Run("Worker", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				actual, err := r.Execute(terms, opts)

				if err != nil {
					t.Fatal(err)
				}

				if !reflect.DeepEqual(
					expected.Results,
					actual.Results,
				) {
					t.Fatal("concurrent ranking mismatch")
				}
			}
		})
	}
}
