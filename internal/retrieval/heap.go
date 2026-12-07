package retrieval

func betterResult(a, b SearchResult) bool {
	if a.Score == b.Score {
		return a.DocID < b.DocID
	}

	return a.Score > b.Score
}

func worseResult(a, b SearchResult) bool {
	return betterResult(b, a)
}

type resultHeap struct {
	items []SearchResult
	limit int
}

func newResultHeap(limit int) *resultHeap {
	if limit < 0 {
		limit = 0
	}

	return &resultHeap{
		items: make([]SearchResult, 0, limit),
		limit: limit,
	}
}

func (h *resultHeap) siftUp(i int) {
	for i > 0 {
		parent := (i - 1) / 2

		if !worseResult(h.items[i], h.items[parent]) {
			return
		}

		h.items[i], h.items[parent] =
			h.items[parent], h.items[i]

		i = parent
	}
}

func (h *resultHeap) siftDown(i int) {
	n := len(h.items)

	for {
		left := 2*i + 1

		if left >= n {
			return
		}

		smallest := left
		right := left + 1

		if right < n &&
			worseResult(h.items[right], h.items[left]) {
			smallest = right
		}

		if !worseResult(h.items[smallest], h.items[i]) {
			return
		}

		h.items[i], h.items[smallest] =
			h.items[smallest], h.items[i]

		i = smallest
	}
}

func (h *resultHeap) Offer(result SearchResult) {
	if h.limit == 0 {
		return
	}

	if len(h.items) < h.limit {
		h.items = append(h.items, result)
		h.siftUp(len(h.items) - 1)
		return
	}

	if !betterResult(result, h.items[0]) {
		return
	}

	h.items[0] = result
	h.siftDown(0)
}

func (h *resultHeap) Results() []SearchResult {
	if len(h.items) == 0 {
		return nil
	}

	results := make([]SearchResult, len(h.items))
	copy(results, h.items)

	sortSearchResults(results)

	return results
}

func selectTopK(
	scores map[uint32]float64,
	k int,
) []SearchResult {
	if k <= 0 || len(scores) == 0 {
		return nil
	}

	if k > len(scores) {
		k = len(scores)
	}

	h := newResultHeap(k)

	for docID, score := range scores {
		h.Offer(SearchResult{
			DocID: docID,
			Score: score,
		})
	}

	return h.Results()
}

func (h *resultHeap) Threshold() (float64, bool) {
	if h.limit == 0 || len(h.items) < h.limit {
		return 0, false
	}

	return h.items[0].Score, true
}
