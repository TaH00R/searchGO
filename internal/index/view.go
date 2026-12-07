package index

import (
	"iter"

	"search-engine/internal/index/internal/snapshot"
)

// PostingList provides read-only access to postings in document ID order.
type PostingList struct {
	entries []Posting
}

// ViewPostings borrows entries. The caller must keep them stable while the view is in use.
func ViewPostings(entries []Posting) PostingList {
	return PostingList{entries: entries}
}

func (list PostingList) Len() int {
	return len(list.entries)
}

func (list PostingList) At(i int) Posting {
	return list.entries[i]
}

func (idx *InvertedIndex) Postings(term string) PostingList {
	return ViewPostings(idx.terms[term])
}

func (idx *InvertedIndex) Terms() iter.Seq2[string, PostingList] {
	return func(yield func(string, PostingList) bool) {
		for term, entries := range idx.terms {
			if !yield(term, ViewPostings(entries)) {
				return
			}
		}
	}
}

func (idx *InvertedIndex) DocumentLength(i int) uint32 {
	return idx.documents[i].Length
}

// Restore takes ownership of decoded or constructed index data. The caller must
// supply postings in document ID order and must not mutate either collection afterwards.
func Restore(terms map[string][]Posting, documents []Document) *InvertedIndex {
	if terms == nil {
		terms = make(map[string][]Posting)
	}
	return &InvertedIndex{terms: terms, documents: documents}
}

// CodecData lends stable backing storage to index codecs during serialization.
// The returned collections must only be read.
func (idx *InvertedIndex) CodecData(_ snapshot.Access) (map[string][]Posting, []Document) {
	return idx.terms, idx.documents
}
