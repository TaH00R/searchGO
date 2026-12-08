package retrieval

import (
	"context"
	"math"
)

type WANDStats struct {
	CandidatesGenerated int
	DocumentsScored     int
	PivotSelections     int
	IteratorAdvances    int
	PostingsSkipped     int
}

type WANDResponse struct {
	Results []SearchResult
	Stats   WANDStats
}

type wandCursor struct {
	termIndex int
	docID     uint32
}

func sortWANDCursors(cursors []wandCursor) {
	for i := 1; i < len(cursors); i++ {
		current := cursors[i]
		j := i

		for j > 0 &&
			cursors[j-1].docID > current.docID {
			cursors[j] = cursors[j-1]
			j--
		}

		cursors[j] = current
	}
}

func collectWANDCursors(
	iterators []weightedIterator,
	cursors []wandCursor,
) []wandCursor {
	cursors = cursors[:0]

	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() {
			continue
		}

		cursors = append(cursors, wandCursor{
			termIndex: i,
			docID:     it.DocID(),
		})
	}

	sortWANDCursors(cursors)

	return cursors
}

func wandUpperBound(
	iterators []weightedIterator,
	target uint32,
) float64 {
	bound := 0.0

	for i := range iterators {
		term := &iterators[i]

		if term.iterator.Valid() &&
			term.iterator.DocID() <= target {
			bound += term.weight
		}
	}

	return bound
}

func selectWANDPivot(
	iterators []weightedIterator,
	cursors []wandCursor,
	threshold float64,
	full bool,
) (uint32, bool) {
	if len(cursors) == 0 {
		return 0, false
	}

	if !full {
		return cursors[0].docID, true
	}

	for i := range cursors {
		candidate := cursors[i].docID

		if i > 0 &&
			candidate == cursors[i-1].docID {
			continue
		}

		bound := wandUpperBound(
			iterators,
			candidate,
		)

		if bound >= threshold {
			return candidate, true
		}
	}

	return 0, false
}

func advanceWANDIterators(
	iterators []weightedIterator,
	pivot uint32,
	stats *WANDStats,
) {
	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() || it.DocID() >= pivot {
			continue
		}

		before := it.Remaining()

		it.Advance(pivot)

		stats.IteratorAdvances++
		stats.PostingsSkipped += before - it.Remaining()
	}
}

func (r *BM25Ranker) scoreWANDCandidate(
	iterators []weightedIterator,
	candidate uint32,
) float64 {
	score := 0.0

	for i := range iterators {
		term := &iterators[i]
		it := &term.iterator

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

func (r *BM25Ranker) SearchTopKWAND(terms []string, limit int) WANDResponse {
	response, _ := r.SearchTopKWANDContext(context.Background(), terms, limit)
	return response
}
func (r *BM25Ranker) SearchTopKWANDContext(
	ctx context.Context,
	terms []string,
	limit int,
) (WANDResponse, error) {
	if err := ctx.Err(); err != nil {
		return WANDResponse{}, err
	}
	if limit <= 0 ||
		r.documentCount == 0 {
		return WANDResponse{}, nil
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
			return WANDResponse{}, err
		}

		return WANDResponse{
			Results: response.Results,
			Stats: WANDStats{
				CandidatesGenerated: response.TotalMatches,
				DocumentsScored:     response.TotalMatches,
			},
		}, nil
	}

	terms = uniqueQueryTerms(terms)

	iterators := r.prepareIterators(
		terms,
		false,
	)

	if len(iterators) == 0 {
		return WANDResponse{}, nil
	}

	for _, term := range iterators {
		if math.IsNaN(term.weight) ||
			math.IsInf(term.weight, 0) ||
			term.weight < 0 {
			response, err := r.executeORDAATContext(ctx,
				terms,
				limit,
			)
			if err != nil {
				return WANDResponse{}, err
			}

			return WANDResponse{
				Results: response.Results,
				Stats: WANDStats{
					CandidatesGenerated: response.TotalMatches,
					DocumentsScored:     response.TotalMatches,
				},
			}, nil
		}
	}

	if len(iterators) == 1 {
		response, err := r.executeORDAATContext(ctx,
			terms,
			limit,
		)
		if err != nil {
			return WANDResponse{}, err
		}

		return WANDResponse{
			Results: response.Results,
			Stats: WANDStats{
				CandidatesGenerated: response.TotalMatches,
				DocumentsScored:     response.TotalMatches,
			},
		}, nil
	}

	h := newResultHeap(
		min(limit, r.documentCount),
	)

	cursors := make(
		[]wandCursor,
		0,
		len(iterators),
	)

	stats := WANDStats{}

	checkpoint := newCancellationCheckpoint(ctx)
	for {
		if err := checkpoint.Check(); err != nil {
			return WANDResponse{}, err
		}
		cursors = collectWANDCursors(
			iterators,
			cursors,
		)

		if len(cursors) == 0 {
			break
		}

		threshold, full := h.Threshold()

		pivot, found := selectWANDPivot(
			iterators,
			cursors,
			threshold,
			full,
		)

		if !found {
			break
		}

		stats.PivotSelections++

		if cursors[0].docID != pivot {
			advanceWANDIterators(
				iterators,
				pivot,
				&stats,
			)

			continue
		}

		stats.CandidatesGenerated++

		score := r.scoreWANDCandidate(
			iterators,
			pivot,
		)

		stats.DocumentsScored++

		h.Offer(SearchResult{
			DocID: pivot,
			Score: score,
		})
	}

	if err := ctx.Err(); err != nil {
		return WANDResponse{}, err
	}
	return WANDResponse{
		Results: h.Results(),
		Stats:   stats,
	}, nil
}
