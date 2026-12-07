package retrieval

import "math"

func LogarithmicTF(frequency uint32) float64 {
	if frequency == 0 {
		return 0
	}

	return 1 + math.Log(float64(frequency))
}

func InverseDocumentFrequency(
	totalDocuments int,
	documentFrequency int,
) float64 {
	if totalDocuments <= 0 ||
		documentFrequency <= 0 ||
		documentFrequency > totalDocuments {
		return 0
	}

	return math.Log(
		float64(totalDocuments) /
			float64(documentFrequency),
	)
}

func TFIDF(
	frequency uint32,
	totalDocuments int,
	documentFrequency int,
) float64 {
	return LogarithmicTF(frequency) *
		InverseDocumentFrequency(
			totalDocuments,
			documentFrequency,
		)
}
