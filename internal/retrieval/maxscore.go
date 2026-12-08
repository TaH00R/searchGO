package retrieval

import (
	"context"
	"math"
	"sort"
)

type MaxScoreStats struct {
	CandidatesGenerated int
	DocumentsScored     int
	CandidatesPruned    int
}

type MaxScoreResponse struct {
	Results []SearchResult
	Stats   MaxScoreStats
}

type maxScoreIterator struct {
	iterator  PostingIterator
	weight    float64
	upper     float64
	essential bool
}

func (r *BM25Ranker) prepareMaxScoreIterators(
	terms []string,
) []maxScoreIterator {
	iterators := make([]maxScoreIterator, 0, len(terms))

	for _, term := range terms {
		postings := r.index.Postings(term)

		if postings.Len() == 0 {
			continue
		}

		weight := BM25IDF(
			r.documentCount,
			postings.Len(),
		) * (r.config.K1 + 1)

		iterators = append(iterators, maxScoreIterator{
			iterator:  NewPostingIterator(postings),
			weight:    weight,
			upper:     weight,
			essential: true,
		})
	}

	return iterators
}

func maxScoreOrder(iterators []maxScoreIterator) []int {
	order := make([]int, len(iterators))

	for i := range order {
		order[i] = i
	}

	sort.Slice(order, func(i, j int) bool {
		a := iterators[order[i]].upper
		b := iterators[order[j]].upper

		if a == b {
			return order[i] < order[j]
		}

		return a < b
	})

	return order
}

func nonessentialBound(iterators []maxScoreIterator) float64 {
	bound := 0.0

	for i := range iterators {
		if !iterators[i].essential {
			bound += iterators[i].upper
		}
	}

	return bound
}

func updateMaxScorePartition(
	iterators []maxScoreIterator,
	order []int,
	start int,
	threshold float64,
) int {
	for start < len(order) {
		i := order[start]

		iterators[i].essential = false

		if nonessentialBound(iterators) >= threshold {
			iterators[i].essential = true
			break
		}

		start++
	}

	return start
}

func nextMaxScoreCandidate(
	iterators []maxScoreIterator,
) (uint32, bool) {
	var candidate uint32
	found := false

	for i := range iterators {
		term := &iterators[i]

		if !term.essential || !term.iterator.Valid() {
			continue
		}

		docID := term.iterator.DocID()

		if !found || docID < candidate {
			candidate = docID
			found = true
		}
	}

	return candidate, found
}

func maxScoreCandidateBound(
	iterators []maxScoreIterator,
	candidate uint32,
) float64 {
	bound := 0.0

	for i := range iterators {
		term := &iterators[i]
		it := &term.iterator

		if !it.Valid() {
			continue
		}

		if term.essential {
			if it.DocID() == candidate {
				bound += term.upper
			}

			continue
		}

		if it.DocID() <= candidate {
			bound += term.upper
		}
	}

	return bound
}

func advanceEssentialCandidate(
	iterators []maxScoreIterator,
	candidate uint32,
) {
	for i := range iterators {
		term := &iterators[i]

		if term.essential &&
			term.iterator.Valid() &&
			term.iterator.DocID() == candidate {
			term.iterator.Next()
		}
	}
}

func (r *BM25Ranker) scoreMaxScoreCandidate(
	iterators []maxScoreIterator,
	candidate uint32,
) float64 {
	score := 0.0

	for i := range iterators {
		term := &iterators[i]
		it := &term.iterator

		if !it.Valid() {
			continue
		}

		if !term.essential {
			it.Advance(candidate)
		}

		if !it.Valid() || it.DocID() != candidate {
			continue
		}

		score += r.scorePosting(
			it.Current(),
			term.weight,
		)

		it.Next()
	}

	return score
}

func (r *BM25Ranker) SearchTopKMaxScore(terms []string, limit int) MaxScoreResponse {
	response, _ := r.SearchTopKMaxScoreContext(context.Background(), terms, limit)
	return response
}
func (r *BM25Ranker) SearchTopKMaxScoreContext(
	ctx context.Context,
	terms []string,
	limit int,
) (MaxScoreResponse, error) {
	if err := ctx.Err(); err != nil {
		return MaxScoreResponse{}, err
	}
	if limit <= 0 || r.documentCount == 0 {
		return MaxScoreResponse{}, nil
	}

	if r.averageLength == 0 {
		response, err := r.ExecuteReferenceContext(
			ctx,
			terms,
			SearchOptions{
				Mode:  "or",
				Rank:  "bm25",
				Limit: limit,
			},
		)

		if err != nil {
			return MaxScoreResponse{}, err
		}

		return MaxScoreResponse{
			Results: response.Results,
			Stats: MaxScoreStats{
				CandidatesGenerated: response.TotalMatches,
				DocumentsScored:     response.TotalMatches,
			},
		}, nil
	}

	terms = uniqueQueryTerms(terms)

	iterators := r.prepareMaxScoreIterators(terms)

	if len(iterators) == 0 {
		return MaxScoreResponse{}, nil
	}

	for _, term := range iterators {
		if math.IsNaN(term.upper) ||
			math.IsInf(term.upper, 0) ||
			term.upper < 0 {
			response, err := r.executeORDAATContext(ctx, terms, limit)
			if err != nil {
				return MaxScoreResponse{}, err
			}

			return MaxScoreResponse{
				Results: response.Results,
				Stats: MaxScoreStats{
					CandidatesGenerated: response.TotalMatches,
					DocumentsScored:     response.TotalMatches,
				},
			}, nil
		}
	}

	order := maxScoreOrder(iterators)
	h := newResultHeap(min(limit, r.documentCount))

	stats := MaxScoreStats{}
	start := 0
	previousThreshold := math.Inf(-1)

	checkpoint := newCancellationCheckpoint(ctx)
	for {
		if err := checkpoint.Check(); err != nil {
			return MaxScoreResponse{}, err
		}
		threshold, full := h.Threshold()

		if full && threshold > previousThreshold {
			start = updateMaxScorePartition(
				iterators,
				order,
				start,
				threshold,
			)

			previousThreshold = threshold
		}

		candidate, found := nextMaxScoreCandidate(iterators)

		if !found {
			break
		}

		stats.CandidatesGenerated++

		if full &&
			maxScoreCandidateBound(iterators, candidate) < threshold {
			stats.CandidatesPruned++

			advanceEssentialCandidate(
				iterators,
				candidate,
			)

			continue
		}

		score := r.scoreMaxScoreCandidate(
			iterators,
			candidate,
		)

		stats.DocumentsScored++

		h.Offer(SearchResult{
			DocID: candidate,
			Score: score,
		})
	}

	if err := ctx.Err(); err != nil {
		return MaxScoreResponse{}, err
	}
	return MaxScoreResponse{
		Results: h.Results(),
		Stats:   stats,
	}, nil
}
