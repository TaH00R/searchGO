package index

import "search-engine/internal/document"

type Posting struct {
	DocID     uint32
	Frequency uint32
}

type Document struct {
	URL    string
	Title  string
	Length uint32
}

type InvertedIndex struct {
	terms     map[string][]Posting
	documents []Document
}

func New() *InvertedIndex {
	return &InvertedIndex{terms: make(map[string][]Posting)}
}

func (idx *InvertedIndex) AddDocument(processed document.ProcessedDocument) uint32 {
	docID := uint32(len(idx.documents))
	idx.documents = append(idx.documents, Document{
		URL:    processed.Document.URL,
		Title:  processed.Document.Title,
		Length: processed.Analysis.Length,
	})

	for term, frequency := range processed.Analysis.TermFrequency {
		idx.terms[term] = append(idx.terms[term], Posting{
			DocID:     docID,
			Frequency: frequency,
		})
	}

	return docID
}
