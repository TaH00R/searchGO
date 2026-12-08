package retrieval

import (
	"context"
	"fmt"
)

func (r *BM25Ranker) ExecuteContext(
	ctx context.Context, terms []string,
	opts SearchOptions,
) (SearchResponse, error) {
	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}
	if err := opts.Validate(); err != nil {
		return SearchResponse{}, err
	}

	if opts.Rank != "bm25" || r.averageLength == 0 {
		return r.ExecuteReferenceContext(ctx, terms, opts)
	}

	terms = uniqueQueryTerms(terms)

	switch opts.Mode {
	case "and":
		return r.executeANDDAATContext(ctx, terms, opts.Limit)

	case "or":
		return r.executeORDAATContext(ctx, terms, opts.Limit)

	default:
		return r.ExecuteReferenceContext(ctx, terms, opts)
	}
}

func (r *AdaptiveRanker) ExecuteContext(
	ctx context.Context,
	terms []string,
	opts AdaptiveSearchOptions,
) (AdaptiveSearchResponse, error) {
	if err := ctx.Err(); err != nil {
		return AdaptiveSearchResponse{}, err
	}
	terms = uniqueQueryTerms(terms)

	plan, err := r.plan(terms, opts)

	if err != nil {
		return AdaptiveSearchResponse{}, err
	}

	if err := ctx.Err(); err != nil {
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
			result, err = r.ranker.ExecuteReferenceContext(ctx,
				terms,
				opts.SearchOptions,
			)
		} else {
			result, err = r.ranker.ExecuteContext(ctx,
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
		result, err := r.ranker.SearchTopKMaxScoreContext(ctx,
			terms,
			opts.Limit,
		)

		if err != nil {
			return AdaptiveSearchResponse{}, err
		}
		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	case StrategyWAND:
		result, err := r.ranker.SearchTopKWANDContext(ctx,
			terms,
			opts.Limit,
		)

		if err != nil {
			return AdaptiveSearchResponse{}, err
		}
		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	case StrategyBlockMax:
		result, err := r.bmw.SearchTopKContext(ctx,
			terms,
			opts.Limit,
		)

		if err != nil {
			return AdaptiveSearchResponse{}, err
		}
		response.Results = result.Results
		response.DocumentsScored =
			result.Stats.DocumentsScored

	default:
		return AdaptiveSearchResponse{}, fmt.Errorf(
			"unsupported retrieval strategy %q",
			plan.Strategy,
		)
	}

	if err := ctx.Err(); err != nil {
		return AdaptiveSearchResponse{}, err
	}
	return response, nil
}
