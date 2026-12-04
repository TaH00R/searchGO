package index

type CollectionStats struct {
	DocumentCount    uint64
	VocabularySize   uint64
	TotalTokens      uint64
	TotalPostings    uint64
	AverageDocLength float64
}

func (idx *InvertedIndex) DocumentCount() int {
	return len(idx.documents)
}

func (idx *InvertedIndex) VocabularySize() int {
	return len(idx.terms)
}

func (idx *InvertedIndex) DocumentFrequency(term string) int {
	return len(idx.terms[term])
}

func (idx *InvertedIndex) CollectionFrequency(term string) uint64 {
	var frequency uint64

	for _, posting := range idx.terms[term] {
		frequency += uint64(posting.Frequency)
	}

	return frequency
}

func (idx *InvertedIndex) Statistics() CollectionStats {
	stats := CollectionStats{
		DocumentCount:  uint64(len(idx.documents)),
		VocabularySize: uint64(len(idx.terms)),
	}

	for _, doc := range idx.documents {
		stats.TotalTokens += uint64(doc.Length)
	}

	for _, postings := range idx.terms {
		stats.TotalPostings += uint64(len(postings))
	}

	if stats.DocumentCount != 0 {
		stats.AverageDocLength =
			float64(stats.TotalTokens) /
				float64(stats.DocumentCount)
	}

	return stats
}
