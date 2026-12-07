package retrieval

import "search-engine/internal/index"

type indexFixture struct {
	terms     map[string][]index.Posting
	documents []index.Document
}

func (fixture *indexFixture) build() *index.InvertedIndex {
	return index.Restore(fixture.terms, fixture.documents)
}

func newTestPostingIterator(entries []index.Posting) PostingIterator {
	return NewPostingIterator(index.ViewPostings(entries))
}
