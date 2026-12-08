package retrieval

import (
	"context"
	"fmt"
)

func intersectGroups(
	ctx context.Context,
	left, right []uint32,
) ([]uint32, error) {
	result := left[:0]
	checkpoint := newCancellationCheckpoint(ctx)

	i, j := 0, 0

	for i < len(left) && j < len(right) {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}

		switch {
		case left[i] == right[j]:
			result = append(result, left[i])
			i++
			j++

		case left[i] < right[j]:
			i++

		default:
			j++
		}
	}

	return result, ctx.Err()
}

func (r *AdaptiveRanker) ExecuteGroupedContext(
	ctx context.Context,
	groups [][]string,
	opts AdaptiveSearchOptions,
) (AdaptiveSearchResponse, error) {
	if err := ctx.Err(); err != nil {
		return AdaptiveSearchResponse{}, err
	}

	if err := opts.SearchOptions.Validate(); err != nil {
		return AdaptiveSearchResponse{}, err
	}

	var terms []string

	for _, group := range groups {
		terms = append(terms, group...)
	}

	terms = uniqueQueryTerms(terms)

	plan, err := r.plan(terms, opts)
	if err != nil {
		return AdaptiveSearchResponse{}, err
	}

	if opts.Mode == "or" {
		return r.ExecuteContext(ctx, terms, opts)
	}

	if opts.Strategy != "" &&
		opts.Strategy != StrategyAuto &&
		opts.Strategy != StrategyReference {
		return AdaptiveSearchResponse{}, fmt.Errorf(
			"grouped AND retrieval requires auto or reference strategy",
		)
	}

	plan.Strategy = StrategyReference
	plan.Reason = "grouped prefix expansion"

	response := AdaptiveSearchResponse{
		Plan:              plan,
		TotalMatchesExact: true,
	}

	var matches []uint32

	for i, group := range groups {
		ids, err := referenceMatchesContext(
			ctx,
			r.ranker.index,
			uniqueQueryTerms(group),
			"or",
		)

		if err != nil {
			return AdaptiveSearchResponse{}, err
		}

		if i == 0 {
			matches = ids
		} else {
			matches, err = intersectGroups(
				ctx,
				matches,
				ids,
			)

			if err != nil {
				return AdaptiveSearchResponse{}, err
			}
		}

		if len(matches) == 0 {
			return response, ctx.Err()
		}
	}

	response.TotalMatches = len(matches)

	if len(matches) == 0 {
		return response, ctx.Err()
	}

	if opts.Rank == "boolean" {
		limit := min(opts.Limit, len(matches))

		response.Results = make([]SearchResult, 0, limit)

		for _, id := range matches[:limit] {
			response.Results = append(
				response.Results,
				SearchResult{
					DocID: id,
					Score: 1,
				},
			)
		}

		return response, ctx.Err()
	}

	var scores map[uint32]float64

	switch opts.Rank {
	case "bm25":
		scores, err = r.ranker.accumulateScoresContext(
			ctx,
			terms,
		)

	case "tfidf":
		scores, err = accumulateTFIDFScoresContext(
			ctx,
			r.ranker.index,
			terms,
		)
	}

	if err != nil {
		return AdaptiveSearchResponse{}, err
	}

	h := newResultHeap(min(opts.Limit, len(matches)))
	checkpoint := newCancellationCheckpoint(ctx)

	for _, id := range matches {
		if err := checkpoint.Check(); err != nil {
			return AdaptiveSearchResponse{}, err
		}

		h.Offer(SearchResult{
			DocID: id,
			Score: scores[id],
		})
	}

	response.Results = h.Results()
	response.DocumentsScored = len(scores)

	return response, ctx.Err()
}
