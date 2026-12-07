package retrieval

import (
	"fmt"

	"search-engine/internal/index"
)

type SearchOptions struct {
	Mode  string
	Rank  string
	Limit int
}

type SearchResponse struct {
	TotalMatches int
	Results      []SearchResult
}

func DefaultSearchOptions() SearchOptions {
	return SearchOptions{
		Mode:  "and",
		Rank:  "bm25",
		Limit: 10,
	}
}

func (opts SearchOptions) Validate() error {
	switch opts.Mode {
	case "and", "or":
	default:
		return fmt.Errorf("invalid query mode %q", opts.Mode)
	}

	switch opts.Rank {
	case "bm25", "tfidf", "boolean":
	default:
		return fmt.Errorf("invalid ranking method %q", opts.Rank)
	}

	if opts.Limit <= 0 {
		return fmt.Errorf("result limit must be positive")
	}

	return nil
}

func searchBoolean(
	idx *index.InvertedIndex,
	terms []string,
	opts SearchOptions,
) SearchResponse {
	var ids []uint32

	if opts.Mode == "and" {
		ids = idx.SearchAND(terms)
	} else {
		ids = idx.SearchOR(terms)
	}

	total := len(ids)

	if len(ids) > opts.Limit {
		ids = ids[:opts.Limit]
	}

	results := make([]SearchResult, 0, len(ids))

	for _, id := range ids {
		results = append(results, SearchResult{
			DocID: id,
		})
	}

	return SearchResponse{
		TotalMatches: total,
		Results:      results,
	}
}

func (r *BM25Ranker) Execute(
	terms []string,
	opts SearchOptions,
) (SearchResponse, error) {
	if err := opts.Validate(); err != nil {
		return SearchResponse{}, err
	}

	if opts.Rank != "bm25" || r.averageLength == 0 {
		return r.ExecuteReference(terms, opts)
	}

	terms = uniqueQueryTerms(terms)

	switch opts.Mode {
	case "and":
		return r.executeANDDAAT(terms, opts.Limit), nil

	case "or":
		return r.executeORDAAT(terms, opts.Limit), nil

	default:
		return r.ExecuteReference(terms, opts)
	}
}

func (r *BM25Ranker) ExecuteReference(
	terms []string,
	opts SearchOptions,
) (SearchResponse, error) {
	if err := opts.Validate(); err != nil {
		return SearchResponse{}, err
	}

	terms = uniqueQueryTerms(terms)

	if len(terms) == 0 {
		return SearchResponse{}, nil
	}

	if opts.Rank == "boolean" {
		return searchBoolean(r.index, terms, opts), nil
	}

	var matches []uint32

	if opts.Mode == "and" {
		matches = r.index.SearchAND(terms)

		if len(matches) == 0 {
			return SearchResponse{}, nil
		}
	}

	var scores map[uint32]float64

	switch opts.Rank {
	case "bm25":
		scores = r.accumulateScores(terms)
	case "tfidf":
		scores = accumulateTFIDFScores(r.index, terms)
	}

	if opts.Mode == "and" {
		limit := min(opts.Limit, len(matches))
		h := newResultHeap(limit)

		for _, id := range matches {
			if score, exists := scores[id]; exists {
				h.Offer(SearchResult{
					DocID: id,
					Score: score,
				})
			}
		}

		return SearchResponse{
			TotalMatches: len(matches),
			Results:      h.Results(),
		}, nil
	}

	return SearchResponse{
		TotalMatches: len(scores),
		Results:      selectTopK(scores, opts.Limit),
	}, nil
}
