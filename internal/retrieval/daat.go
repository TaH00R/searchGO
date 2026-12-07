package retrieval

import (
	"search-engine/internal/index"
)

type weightedIterator struct {
	iterator PostingIterator
	weight   float64
}

func (r *BM25Ranker) prepareIterators(
	terms []string,
	requireAll bool,
) []weightedIterator {
	iterators := make([]weightedIterator, 0, len(terms))

	for _, term := range terms {
		postings := r.index.Postings(term)

		if postings.Len() == 0 {
			if requireAll {
				return nil
			}

			continue
		}

		iterators = append(iterators, weightedIterator{
			iterator: NewPostingIterator(postings),
			weight: BM25IDF(
				r.documentCount,
				postings.Len(),
			) * (r.config.K1 + 1),
		})
	}

	return iterators
}

func shortestIterator(iterators []weightedIterator) int {
	shortest := 0

	for i := 1; i < len(iterators); i++ {
		if iterators[i].iterator.Remaining() <
			iterators[shortest].iterator.Remaining() {
			shortest = i
		}
	}

	return shortest
}

func (r *BM25Ranker) scorePosting(
	posting index.Posting,
	weight float64,
) float64 {
	tf := float64(posting.Frequency)

	return weight *
		(tf / (tf + r.normalization[posting.DocID]))
}

func (r *BM25Ranker) executeANDDAAT(
	terms []string,
	limit int,
) SearchResponse {
	if len(terms) == 0 ||
		r.documentCount == 0 ||
		r.averageLength == 0 ||
		limit <= 0 {
		return SearchResponse{}
	}

	iterators := r.prepareIterators(terms, true)

	if len(iterators) == 0 {
		return SearchResponse{}
	}

	leadIndex := shortestIterator(iterators)
	lead := &iterators[leadIndex].iterator

	h := newResultHeap(min(limit, lead.Remaining()))
	total := 0

	for lead.Valid() {
		candidate := lead.DocID()
		matched := true

		for i := range iterators {
			if i == leadIndex {
				continue
			}

			it := &iterators[i].iterator

			if !it.Advance(candidate) {
				return SearchResponse{
					TotalMatches: total,
					Results:      h.Results(),
				}
			}

			if it.DocID() != candidate {
				lead.Advance(it.DocID())
				matched = false
				break
			}
		}

		if !matched {
			continue
		}

		score := 0.0

		for i := range iterators {
			term := &iterators[i]

			score += r.scorePosting(
				term.iterator.Current(),
				term.weight,
			)
		}

		total++

		h.Offer(SearchResult{
			DocID: candidate,
			Score: score,
		})

		lead.Next()
	}

	return SearchResponse{
		TotalMatches: total,
		Results:      h.Results(),
	}
}

func nextCandidate(iterators []weightedIterator) (uint32, bool) {
	var candidate uint32
	found := false

	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() {
			continue
		}

		docID := it.DocID()

		if !found || docID < candidate {
			candidate = docID
			found = true
		}
	}

	return candidate, found
}

func (r *BM25Ranker) executeORDAAT(
	terms []string,
	limit int,

) SearchResponse {
	if len(terms) == 0 ||
		r.documentCount == 0 ||
		r.averageLength == 0 ||
		limit <= 0 {
		return SearchResponse{}
	}

	iterators := r.prepareIterators(terms, false)

	if len(iterators) == 0 {
		return SearchResponse{}
	}

	h := newResultHeap(min(limit, r.documentCount))
	total := 0

	for {
		candidate, found := nextCandidate(iterators)

		if !found {
			break
		}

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

		total++

		h.Offer(SearchResult{
			DocID: candidate,
			Score: score,
		})
	}

	return SearchResponse{
		TotalMatches: total,
		Results:      h.Results(),
	}
}
