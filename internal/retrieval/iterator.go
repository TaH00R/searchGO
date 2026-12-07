package retrieval

import (
	"search-engine/internal/index"
)

type PostingIterator struct {
	postings index.PostingList
	position int
}

func NewPostingIterator(postings index.PostingList) PostingIterator {
	return PostingIterator{
		postings: postings,
	}
}

func (it *PostingIterator) Valid() bool {
	return it.position < it.postings.Len()
}

func (it *PostingIterator) Current() index.Posting {
	return it.postings.At(it.position)
}

func (it *PostingIterator) DocID() uint32 {
	return it.postings.At(it.position).DocID
}

func (it *PostingIterator) Next() {
	if it.Valid() {
		it.position++
	}
}

func (it *PostingIterator) Remaining() int {
	return it.postings.Len() - it.position
}

func (it *PostingIterator) Advance(target uint32) bool {
	if !it.Valid() {
		return false
	}

	if it.DocID() >= target {
		return true
	}

	start := it.position
	remaining := it.postings.Len() - start

	lo := start + 1
	hi := it.postings.Len()
	step := 1

	for step < remaining {
		probe := start + step

		if it.postings.At(probe).DocID >= target {
			hi = probe + 1
			break
		}

		lo = probe + 1

		if step > (remaining-1)/2 {
			break
		}

		step *= 2
	}

	for lo < hi {
		mid := lo + (hi-lo)/2

		if it.postings.At(mid).DocID < target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}

	it.position = lo
	return it.Valid()
}
