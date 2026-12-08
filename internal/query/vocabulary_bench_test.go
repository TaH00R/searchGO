package query

import (
	"fmt"
	"testing"

	"search-engine/internal/index"
)

func benchmarkVocabulary(size int) *Vocabulary {
	terms := make(map[string][]index.Posting, size)

	for i := 0; i < size; i++ {
		terms[fmt.Sprintf("term%06d", i)] = nil
	}

	return NewVocabulary(index.Restore(terms, nil))
}

func BenchmarkVocabularyPrefix(b *testing.B) {
	for _, size := range []int{1000, 50000, 100000, 1000000} {
		b.Run(fmt.Sprintf("terms_%d", size), func(b *testing.B) {
			v := benchmarkVocabulary(size)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				v.Prefix("term0001", 10)
			}
		})
	}
}

func BenchmarkVocabularyContains(b *testing.B) {
	v := benchmarkVocabulary(50000)

	b.ReportAllocs()

	for b.Loop() {
		v.Contains("term025000")
	}
}

func BenchmarkVocabularyPrefixParallel(b *testing.B) {
	v := benchmarkVocabulary(50000)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			v.Prefix("term0001", 10)
		}
	})
}

func BenchmarkVocabularyRankedPrefix(b *testing.B) {
	v := benchmarkVocabulary(50000)

	b.ReportAllocs()

	for b.Loop() {
		v.RankedPrefix("term0001", 8)
	}
}

func BenchmarkVocabularyRelevantPrefix(b *testing.B) {
	v := benchmarkVocabulary(50000)

	b.ReportAllocs()

	for b.Loop() {
		v.RelevantPrefix("term0001", 8)
	}
}

func BenchmarkVocabularyBroadPrefix(b *testing.B) {
	v := benchmarkVocabulary(50000)

	b.ReportAllocs()

	for b.Loop() {
		v.RelevantPrefix("term", 8)
	}
}
