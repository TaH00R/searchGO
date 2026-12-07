package retrieval

import (
	"fmt"
	"math"
)

type RetrievalStrategy string

const (
	StrategyAuto      RetrievalStrategy = "auto"
	StrategyReference RetrievalStrategy = "reference"
	StrategyDAAT      RetrievalStrategy = "daat"
	StrategyMaxScore  RetrievalStrategy = "maxscore"
	StrategyWAND      RetrievalStrategy = "wand"
	StrategyBlockMax  RetrievalStrategy = "blockmax"
)

type PlannerConfig struct {
	BlockSize         int
	MinPostings       uint64
	SingleTermDensity float64
	DensePairDensity  float64
	DensePairRatio    float64
	WANDRatio         float64
	WANDDensity       float64
	MaxScoreRatio     float64
	LargeKFactor      int
}

func DefaultPlannerConfig() PlannerConfig {
	return PlannerConfig{
		BlockSize:         16,
		MinPostings:       4096,
		SingleTermDensity: 0.10,
		DensePairDensity:  0.15,
		DensePairRatio:    3,
		WANDRatio:         32,
		WANDDensity:       0.50,
		MaxScoreRatio:     4,
		LargeKFactor:      16,
	}
}

func (cfg PlannerConfig) Validate() error {
	if cfg.BlockSize <= 0 ||
		cfg.MinPostings == 0 ||
		cfg.LargeKFactor <= 0 {
		return fmt.Errorf("invalid planner limits")
	}

	for _, value := range []float64{
		cfg.SingleTermDensity,
		cfg.DensePairDensity,
		cfg.WANDDensity,
	} {
		if math.IsNaN(value) ||
			value < 0 ||
			value > 1 {
			return fmt.Errorf("invalid density threshold")
		}
	}

	for _, value := range []float64{
		cfg.DensePairRatio,
		cfg.WANDRatio,
		cfg.MaxScoreRatio,
	} {
		if math.IsNaN(value) ||
			math.IsInf(value, 0) ||
			value < 1 {
			return fmt.Errorf("invalid DF ratio threshold")
		}
	}

	return nil
}

type QueryFeatures struct {
	Terms         int
	ActiveTerms   int
	MissingTerms  int
	TotalPostings uint64
	MinDF         int
	MaxDF         int
	DFRatio       float64
	MaxDensity    float64
}

type QueryPlan struct {
	Strategy RetrievalStrategy
	Features QueryFeatures
	Reason   string
}

type AdaptiveSearchOptions struct {
	SearchOptions
	Strategy          RetrievalStrategy
	RequireExactCount bool
}

func DefaultAdaptiveSearchOptions() AdaptiveSearchOptions {
	return AdaptiveSearchOptions{
		SearchOptions:     DefaultSearchOptions(),
		Strategy:          StrategyAuto,
		RequireExactCount: true,
	}
}

type AdaptiveSearchResponse struct {
	Results           []SearchResult
	TotalMatches      int
	TotalMatchesExact bool
	DocumentsScored   int
	Plan              QueryPlan
}

type AdaptiveRanker struct {
	ranker *BM25Ranker
	bmw    *BlockMaxRanker
	config PlannerConfig
}

func NewAdaptiveRanker(
	ranker *BM25Ranker,
	config PlannerConfig,
) (*AdaptiveRanker, error) {
	if ranker == nil {
		return nil, fmt.Errorf("nil BM25 ranker")
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	bmw, err := NewBlockMaxRanker(
		ranker,
		config.BlockSize,
	)

	if err != nil {
		return nil, err
	}

	return &AdaptiveRanker{
		ranker: ranker,
		bmw:    bmw,
		config: config,
	}, nil
}

func (r *AdaptiveRanker) analyze(
	terms []string,
) QueryFeatures {
	features := QueryFeatures{
		Terms: len(terms),
	}

	for _, term := range terms {
		df := r.ranker.index.DocumentFrequency(term)

		if df == 0 {
			features.MissingTerms++
			continue
		}

		features.ActiveTerms++
		features.TotalPostings += uint64(df)

		if features.MinDF == 0 || df < features.MinDF {
			features.MinDF = df
		}

		if df > features.MaxDF {
			features.MaxDF = df
		}
	}

	if features.MinDF > 0 {
		features.DFRatio =
			float64(features.MaxDF) /
				float64(features.MinDF)
	}

	if r.ranker.documentCount > 0 {
		features.MaxDensity =
			float64(features.MaxDF) /
				float64(r.ranker.documentCount)
	}

	return features
}

func (r *AdaptiveRanker) selectStrategy(
	features QueryFeatures,
	opts AdaptiveSearchOptions,
) QueryPlan {
	plan := QueryPlan{
		Strategy: StrategyDAAT,
		Features: features,
	}

	if opts.Rank != "bm25" {
		plan.Strategy = StrategyReference
		plan.Reason = "non-BM25 ranking"
		return plan
	}

	if opts.Mode == "and" {
		plan.Reason = "conjunctive retrieval"
		return plan
	}

	if opts.RequireExactCount {
		plan.Reason = "exact match count required"
		return plan
	}

	if !r.bmw.safe {
		plan.Strategy = StrategyReference
		plan.Reason = "unsafe score bounds"
		return plan
	}

	if features.ActiveTerms == 0 {
		plan.Reason = "no matching terms"
		return plan
	}

	if features.TotalPostings < r.config.MinPostings {
		plan.Reason = "small posting workload"
		return plan
	}

	candidates := min(
		features.TotalPostings,
		uint64(r.ranker.documentCount),
	)

	if float64(opts.Limit)*float64(r.config.LargeKFactor) >=
		float64(candidates) {
		plan.Reason = "large result limit"
		return plan
	}

	if features.ActiveTerms == 1 {
		if features.MaxDensity >=
			r.config.SingleTermDensity {
			plan.Strategy = StrategyBlockMax
			plan.Reason = "dense single-term query"
		} else {
			plan.Reason = "selective single-term query"
		}

		return plan
	}

	minDensity := float64(features.MinDF) /
		float64(r.ranker.documentCount)

	if features.ActiveTerms == 2 {
		if features.DFRatio >= r.config.WANDRatio &&
			features.MaxDensity >= r.config.WANDDensity {
			plan.Strategy = StrategyWAND
			plan.Reason = "extreme posting imbalance"
			return plan
		}

		if features.DFRatio <= r.config.DensePairRatio &&
			minDensity >= r.config.DensePairDensity {
			plan.Strategy = StrategyBlockMax
			plan.Reason = "dense balanced posting lists"
			return plan
		}
	}

	if features.DFRatio >= r.config.MaxScoreRatio {
		plan.Strategy = StrategyMaxScore
		plan.Reason = "imbalanced posting lists"
		return plan
	}

	plan.Reason = "conservative exhaustive retrieval"

	return plan
}

func isPrunedStrategy(strategy RetrievalStrategy) bool {
	return strategy == StrategyMaxScore ||
		strategy == StrategyWAND ||
		strategy == StrategyBlockMax
}

func (r *AdaptiveRanker) plan(
	terms []string,
	opts AdaptiveSearchOptions,
) (QueryPlan, error) {
	if err := opts.SearchOptions.Validate(); err != nil {
		return QueryPlan{}, err
	}

	features := r.analyze(terms)

	switch opts.Strategy {
	case "", StrategyAuto:
		return r.selectStrategy(features, opts), nil

	case StrategyReference, StrategyDAAT,
		StrategyMaxScore, StrategyWAND, StrategyBlockMax:
	default:
		return QueryPlan{}, fmt.Errorf(
			"unknown retrieval strategy %q",
			opts.Strategy,
		)
	}

	if isPrunedStrategy(opts.Strategy) {
		if opts.Rank != "bm25" || opts.Mode != "or" {
			return QueryPlan{}, fmt.Errorf(
				"dynamic pruning requires BM25 OR retrieval",
			)
		}

		if opts.RequireExactCount {
			return QueryPlan{}, fmt.Errorf(
				"dynamic pruning cannot guarantee exact match counts",
			)
		}
	}

	if opts.Strategy == StrategyDAAT &&
		opts.Rank != "bm25" {
		return QueryPlan{}, fmt.Errorf(
			"DAAT strategy requires BM25 ranking",
		)
	}

	strategy := opts.Strategy
	reason := "explicit strategy override"

	if isPrunedStrategy(strategy) && !r.bmw.safe {
		strategy = StrategyReference
		reason = "unsafe score bounds"
	}

	return QueryPlan{
		Strategy: strategy,
		Features: features,
		Reason:   reason,
	}, nil
}

func (r *AdaptiveRanker) Plan(
	terms []string,
	opts AdaptiveSearchOptions,
) (QueryPlan, error) {
	return r.plan(
		uniqueQueryTerms(terms),
		opts,
	)
}

func (r *AdaptiveRanker) Execute(
	terms []string,
	opts AdaptiveSearchOptions,
) (AdaptiveSearchResponse, error) {
	terms = uniqueQueryTerms(terms)

	plan, err := r.plan(terms, opts)

	if err != nil {
		return AdaptiveSearchResponse{}, err
	}

	response := AdaptiveSearchResponse{
		Plan:         plan,
		TotalMatches: -1,
	}

	switch plan.Strategy {
	case StrategyReference, StrategyDAAT:
		var result SearchResponse
		var err error

		if plan.Strategy == StrategyReference {
			result, err = r.ranker.ExecuteReference(
				terms,
				opts.SearchOptions,
			)
		} else {
			result, err = r.ranker.Execute(
				terms,
				opts.SearchOptions,
			)
		}

		if err != nil {
			return AdaptiveSearchResponse{}, err
		}

		response.Results = result.Results
		response.TotalMatches = result.TotalMatches
		response.TotalMatchesExact = true

		if opts.Rank == "bm25" &&
			plan.Strategy == StrategyDAAT {
			response.DocumentsScored = result.TotalMatches
		} else {
			response.DocumentsScored = -1
		}

	case StrategyMaxScore:
		result := r.ranker.SearchTopKMaxScore(
			terms,
			opts.Limit,
		)

		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	case StrategyWAND:
		result := r.ranker.SearchTopKWAND(
			terms,
			opts.Limit,
		)

		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	case StrategyBlockMax:
		result := r.bmw.SearchTopK(
			terms,
			opts.Limit,
		)

		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	default:
		return AdaptiveSearchResponse{}, fmt.Errorf(
			"unsupported retrieval strategy %q",
			plan.Strategy,
		)
	}

	return response, nil
}
