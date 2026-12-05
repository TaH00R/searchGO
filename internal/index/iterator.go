package index

type PostingIterator struct {
	postings []Posting
	position int
}

func NewPostingIterator(postings []Posting) PostingIterator {
	return PostingIterator{
		postings: postings,
	}
}

func (it *PostingIterator) Valid() bool {
	return it.position < len(it.postings)
}

func (it *PostingIterator) Current() Posting {
	return it.postings[it.position]
}

func (it *PostingIterator) DocID() uint32 {
	return it.postings[it.position].DocID
}

func (it *PostingIterator) Next() {
	if it.Valid() {
		it.position++
	}
}

func (it *PostingIterator) Remaining() int {
	return len(it.postings) - it.position
}

func (it *PostingIterator) Advance(target uint32) bool {
	if !it.Valid() {
		return false
	}

	if it.DocID() >= target {
		return true
	}

	start := it.position
	remaining := len(it.postings) - start

	lo := start + 1
	hi := len(it.postings)
	step := 1

	for step < remaining {
		probe := start + step

		if it.postings[probe].DocID >= target {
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

		if it.postings[mid].DocID < target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}

	it.position = lo
	return it.Valid()
}
