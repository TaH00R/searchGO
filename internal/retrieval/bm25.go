package retrieval

import (
	"errors"
	"math"

	"search-engine/internal/index"
)

type BM25Config struct {
	K1 float64
	B  float64
}

func DefaultBM25Config() BM25Config {
	return BM25Config{
		K1: 1.2,
		B:  0.75,
	}
}

func (cfg BM25Config) Validate() error {
	if math.IsNaN(cfg.K1) ||
		math.IsInf(cfg.K1, 0) ||
		cfg.K1 < 0 {
		return errors.New("k1 must be finite and non-negative")
	}

	if math.IsNaN(cfg.B) ||
		math.IsInf(cfg.B, 0) ||
		cfg.B < 0 ||
		cfg.B > 1 {
		return errors.New("b must be between 0 and 1")
	}

	return nil
}

func BM25IDF(totalDocuments, documentFrequency int) float64 {
	if totalDocuments <= 0 ||
		documentFrequency <= 0 ||
		documentFrequency > totalDocuments {
		return 0
	}

	n := float64(totalDocuments)
	df := float64(documentFrequency)

	return math.Log1p(
		(n - df + 0.5) / (df + 0.5),
	)
}

func BM25TermScore(
	frequency uint32,
	documentLength uint32,
	averageLength float64,
	idf float64,
	cfg BM25Config,
) float64 {
	if frequency == 0 || averageLength <= 0 {
		return 0
	}

	tf := float64(frequency)

	normalization := cfg.K1 * (1 - cfg.B +
		cfg.B*float64(documentLength)/averageLength)

	return idf * (tf * (cfg.K1 + 1) /
		(tf + normalization))
}

type BM25Ranker struct {
	index         *index.InvertedIndex
	config        BM25Config
	normalization []float64
	averageLength float64
	documentCount int
}

func NewBM25Ranker(
	idx *index.InvertedIndex,
	cfg BM25Config,
) (*BM25Ranker, error) {
	if idx == nil {
		return nil, errors.New("index must not be nil")
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	var totalLength uint64

	for i := 0; i < idx.DocumentCount(); i++ {
		totalLength += uint64(idx.DocumentLength(i))
	}

	count := idx.DocumentCount()
	averageLength := 0.0

	if count > 0 {
		averageLength = float64(totalLength) / float64(count)
	}

	ranker := &BM25Ranker{
		index:         idx,
		config:        cfg,
		normalization: make([]float64, count),
		averageLength: averageLength,
		documentCount: count,
	}

	if averageLength == 0 {
		return ranker, nil
	}

	for i := 0; i < count; i++ {
		ranker.normalization[i] = cfg.K1 * (1 - cfg.B +
			cfg.B*float64(idx.DocumentLength(i))/averageLength)
	}

	return ranker, nil
}

func (r *BM25Ranker) AverageDocumentLength() float64 {
	return r.averageLength
}

func (r *BM25Ranker) accumulateScores(
	terms []string,
) map[uint32]float64 {
	if len(terms) == 0 ||
		r.documentCount == 0 ||
		r.averageLength == 0 {
		return nil
	}

	terms = uniqueQueryTerms(terms)
	scores := make(map[uint32]float64)

	for _, term := range terms {
		postings := r.index.Postings(term)

		if postings.Len() == 0 {
			continue
		}

		idf := BM25IDF(
			r.documentCount,
			postings.Len(),
		)

		weight := idf * (r.config.K1 + 1)

		for i := 0; i < postings.Len(); i++ {
			posting := postings.At(i)
			tf := float64(posting.Frequency)

			score := weight *
				(tf / (tf + r.normalization[posting.DocID]))

			scores[posting.DocID] += score
		}
	}

	return scores
}

func (r *BM25Ranker) Search(
	terms []string,
) []SearchResult {
	scores := r.accumulateScores(terms)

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

func (r *BM25Ranker) SearchTopK(
	terms []string,
	k int,
) []SearchResult {
	if k <= 0 {
		return nil
	}

	return selectTopK(r.accumulateScores(terms), k)
}
