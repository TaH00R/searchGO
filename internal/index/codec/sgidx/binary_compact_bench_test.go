package sgidx

import (
	"fmt"
	"testing"

	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func BenchmarkCorpusBinaryCompact(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		b.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil,
		terms,
		entries,
	)

	if err != nil {
		b.Fatal(err)
	}

	documentCount := uint64(idx.DocumentCount())

	for _, workers := range []int{4, 6, 8, 12} {
		b.Run(fmt.Sprintf("workers_%d", workers), func(b *testing.B) {
			b.Run("Original", func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(count) * 8)

				for b.Loop() {
					_, err := decodeBinaryPostingsParallel(
						encoded,
						entries,
						count,
						documentCount,
						workers,
					)

					if err != nil {
						b.Fatal(err)
					}
				}
			})

			b.Run("Compact", func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(count) * 8)

				for b.Loop() {
					_, err := decodeBinaryPostingsCompact(
						encoded,
						entries,
						count,
						documentCount,
						workers,
					)

					if err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func BenchmarkCorpusBinaryPlanning(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		b.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil,
		terms,
		entries,
	)

	if err != nil {
		b.Fatal(err)
	}

	documentCount := uint64(idx.DocumentCount())

	b.Run("Original", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			tasks, err := planBinaryPostingTasks(
				encoded,
				entries,
				count,
				documentCount,
			)

			if err != nil {
				b.Fatal(err)
			}

			partitionBinaryPostingTasks(tasks, 8)
		}
	})

	b.Run("Compact", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			_, err := planBinaryCompactRanges(
				encoded,
				entries,
				count,
				documentCount,
				8,
			)

			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
