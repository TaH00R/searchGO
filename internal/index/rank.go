package index

import "sort"

type SearchResult struct {
	DocID uint32
	Score float64
}

func uniqueQueryTerms(terms []string) []string {
	seen := make(map[string]struct{}, len(terms))
	result := make([]string, 0, len(terms))

	for _, term := range terms {
		if term == "" {
			continue
		}

		if _, exists := seen[term]; exists {
			continue
		}

		seen[term] = struct{}{}
		result = append(result, term)
	}

	return result
}

func sortSearchResults(results []SearchResult) {
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].DocID < results[j].DocID
		}

		return results[i].Score > results[j].Score
	})
}

func (idx *InvertedIndex) accumulateTFIDFScores(
	terms []string,
) map[uint32]float64 {
	if len(terms) == 0 || len(idx.documents) == 0 {
		return nil
	}

	terms = uniqueQueryTerms(terms)
	scores := make(map[uint32]float64)
	totalDocuments := len(idx.documents)

	for _, term := range terms {
		postings := idx.terms[term]

		if len(postings) == 0 {
			continue
		}

		idf := InverseDocumentFrequency(
			totalDocuments,
			len(postings),
		)

		for _, posting := range postings {
			score := LogarithmicTF(posting.Frequency) * idf
			scores[posting.DocID] += score
		}
	}

	return scores
}

func (idx *InvertedIndex) SearchTFIDF(
	terms []string,
) []SearchResult {
	scores := idx.accumulateTFIDFScores(terms)

	if len(scores) == 0 {
		return nil
	}

	results := make([]SearchResult, 0, len(scores))

	for docID, score := range scores {
		results = append(results, SearchResult{
			DocID: docID,
			Score: score,
		})
	}

	sortSearchResults(results)

	return results
}

func (idx *InvertedIndex) SearchTFIDFTopK(
	terms []string,
	k int,
) []SearchResult {
	if k <= 0 {
		return nil
	}

	return selectTopK(
		idx.accumulateTFIDFScores(terms),
		k,
	)
}
