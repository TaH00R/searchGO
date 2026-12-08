package retrieval

import (
	"context"
	"search-engine/internal/index"
)

func referenceMatchesContext(ctx context.Context, idx *index.InvertedIndex, terms []string, mode string) ([]uint32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var matches []uint32
	checkpoint := newCancellationCheckpoint(ctx)
	for i, term := range terms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		postings := idx.Postings(term)
		if mode == "and" && postings.Len() == 0 {
			return nil, nil
		}
		if i == 0 || (mode == "or" && len(matches) == 0) {
			matches = make([]uint32, postings.Len())
			for j := range matches {
				if err := checkpoint.Check(); err != nil {
					return nil, err
				}
				matches[j] = postings.At(j).DocID
			}
			continue
		}
		if mode == "and" {
			merged, err := intersectReferenceContext(matches, postings, &checkpoint)
			if err != nil {
				return nil, err
			}
			matches = merged
			if len(matches) == 0 {
				return nil, ctx.Err()
			}
		} else {
			if postings.Len() == 0 {
				continue
			}
			merged, err := unionReferenceContext(matches, postings, &checkpoint)
			if err != nil {
				return nil, err
			}
			matches = merged
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return matches, nil
}

func intersectReferenceContext(left []uint32, right index.PostingList, checkpoint *cancellationCheckpoint) ([]uint32, error) {
	matches := left[:0]
	i, j := 0, 0
	for i < len(left) && j < right.Len() {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}
		id := right.At(j).DocID
		switch {
		case left[i] == id:
			matches = append(matches, id)
			i++
			j++
		case left[i] < id:
			i++
		default:
			j++
		}
	}
	return matches, nil
}

func unionReferenceContext(left []uint32, right index.PostingList, checkpoint *cancellationCheckpoint) ([]uint32, error) {
	matches := make([]uint32, 0, len(left)+right.Len())
	i, j := 0, 0
	for i < len(left) && j < right.Len() {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}
		id := right.At(j).DocID
		switch {
		case left[i] == id:
			matches = append(matches, id)
			i++
			j++
		case left[i] < id:
			matches = append(matches, left[i])
			i++
		default:
			matches = append(matches, id)
			j++
		}
	}
	for ; i < len(left); i++ {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}
		matches = append(matches, left[i])
	}
	for ; j < right.Len(); j++ {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}
		matches = append(matches, right.At(j).DocID)
	}
	return matches, nil
}

func searchBooleanContext(ctx context.Context, idx *index.InvertedIndex, terms []string, opts SearchOptions) (SearchResponse, error) {
	ids, err := referenceMatchesContext(ctx, idx, terms, opts.Mode)
	if err != nil {
		return SearchResponse{}, err
	}
	total := len(ids)
	if len(ids) > opts.Limit {
		ids = ids[:opts.Limit]
	}
	results := make([]SearchResult, 0, len(ids))
	checkpoint := newCancellationCheckpoint(ctx)
	for _, id := range ids {
		if err := checkpoint.Check(); err != nil {
			return SearchResponse{}, err
		}
		results = append(results, SearchResult{DocID: id})
	}
	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}
	return SearchResponse{TotalMatches: total, Results: results}, nil
}
func (r *BM25Ranker) accumulateScoresContext(
	ctx context.Context, terms []string,
) (map[uint32]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(terms) == 0 ||
		r.documentCount == 0 ||
		r.averageLength == 0 {
		return nil, ctx.Err()
	}

	terms = uniqueQueryTerms(terms)
	scores := make(map[uint32]float64)

	checkpoint := newCancellationCheckpoint(ctx)
	for _, term := range terms {
		postings := r.index.Postings(term)

		if postings.Len() == 0 {
			continue
		}

		idf := BM25IDF(
			r.documentCount,
			postings.Len(),
		)

		weight := idf * (r.config.K1 + 1)

		for i := 0; i < postings.Len(); i++ {
			if err := checkpoint.Check(); err != nil {
				return nil, err
			}
			posting := postings.At(i)
			tf := float64(posting.Frequency)

			score := weight *
				(tf / (tf + r.normalization[posting.DocID]))

			scores[posting.DocID] += score
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return scores, nil
}

func accumulateTFIDFScoresContext(
	ctx context.Context, idx *index.InvertedIndex,
	terms []string,
) (map[uint32]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(terms) == 0 || idx.DocumentCount() == 0 {
		return nil, ctx.Err()
	}

	terms = uniqueQueryTerms(terms)
	scores := make(map[uint32]float64)
	totalDocuments := idx.DocumentCount()

	checkpoint := newCancellationCheckpoint(ctx)
	for _, term := range terms {
		postings := idx.Postings(term)

		if postings.Len() == 0 {
			continue
		}

		idf := InverseDocumentFrequency(
			totalDocuments,
			postings.Len(),
		)

		for i := 0; i < postings.Len(); i++ {
			if err := checkpoint.Check(); err != nil {
				return nil, err
			}
			posting := postings.At(i)
			score := LogarithmicTF(posting.Frequency) * idf
			scores[posting.DocID] += score
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return scores, nil
}

func selectTopKContext(
	ctx context.Context, scores map[uint32]float64,
	k int,
) ([]SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if k <= 0 || len(scores) == 0 {
		return nil, ctx.Err()
	}

	if k > len(scores) {
		k = len(scores)
	}

	h := newResultHeap(k)

	checkpoint := newCancellationCheckpoint(ctx)
	for docID, score := range scores {
		if err := checkpoint.Check(); err != nil {
			return nil, err
		}
		h.Offer(SearchResult{
			DocID: docID,
			Score: score,
		})
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := h.Results()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}
func (r *BM25Ranker) ExecuteReferenceContext(
	ctx context.Context, terms []string,
	opts SearchOptions,
) (SearchResponse, error) {
	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}
	if ctx.Done() == nil {
		return r.ExecuteReference(terms, opts)
	}
	if err := opts.Validate(); err != nil {
		return SearchResponse{}, err
	}

	terms = uniqueQueryTerms(terms)

	if len(terms) == 0 {
		return SearchResponse{}, nil
	}

	if opts.Rank == "boolean" {
		return searchBooleanContext(ctx, r.index, terms, opts)
	}

	var matches []uint32

	if opts.Mode == "and" {
		var err error
		matches, err = referenceMatchesContext(ctx, r.index, terms, "and")
		if err != nil {
			return SearchResponse{}, err
		}

		if len(matches) == 0 {
			return SearchResponse{}, nil
		}
	}

	var scores map[uint32]float64
	var err error

	switch opts.Rank {
	case "bm25":
		scores, err = r.accumulateScoresContext(ctx, terms)
	case "tfidf":
		scores, err = accumulateTFIDFScoresContext(ctx, r.index, terms)
	}

	if err != nil {
		return SearchResponse{}, err
	}
	if opts.Mode == "and" {
		limit := min(opts.Limit, len(matches))
		h := newResultHeap(limit)

		checkpoint := newCancellationCheckpoint(ctx)
		for _, id := range matches {
			if err := checkpoint.Check(); err != nil {
				return SearchResponse{}, err
			}
			if score, exists := scores[id]; exists {
				h.Offer(SearchResult{
					DocID: id,
					Score: score,
				})
			}
		}

		results := h.Results()
		if err := ctx.Err(); err != nil {
			return SearchResponse{}, err
		}
		return SearchResponse{
			TotalMatches: len(matches),
			Results:      results,
		}, nil
	}

	results, err := selectTopKContext(ctx, scores, opts.Limit)
	if err != nil {
		return SearchResponse{}, err
	}
	return SearchResponse{
		TotalMatches: len(scores),
		Results:      results,
	}, nil
}
