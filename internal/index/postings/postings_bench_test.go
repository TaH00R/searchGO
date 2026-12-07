package postings

import (
	"fmt"
	"testing"

	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func BenchmarkPostingsCodec(b *testing.B) {
	for _, count := range []int{
		16,
		128,
		1024,
		16384,
		60000,
	} {
		postings := make([]index.Posting, count)

		var docID uint32

		for i := range postings {
			docID += uint32(i%17) + 1

			postings[i] = index.Posting{
				DocID:     docID,
				Frequency: uint32(i%5) + 1,
			}
		}

		encoded, err := Encode(nil, postings)

		if err != nil {
			b.Fatal(err)
		}

		b.Run(fmt.Sprintf("%d/Encode", count), func(b *testing.B) {
			buffer := make([]byte, 0, len(encoded))

			b.ReportAllocs()
			b.SetBytes(int64(count) * 8)

			for b.Loop() {
				buffer, err = Encode(
					buffer[:0],
					postings,
				)

				if err != nil {
					b.Fatal(err)
				}
			}

			b.ReportMetric(
				float64(count)/8*8*
					float64(b.N)/b.Elapsed().Seconds(),
				"postings/sec",
			)

			b.ReportMetric(
				float64(len(encoded))/float64(count),
				"B/posting",
			)
		})

		b.Run(fmt.Sprintf("%d/Decode", count), func(b *testing.B) {
			buffer := make([]index.Posting, 0, count)

			b.ReportAllocs()
			b.SetBytes(int64(count) * 8)

			for b.Loop() {
				buffer, err = DecodeInto(
					buffer[:0],
					encoded,
					count,
				)

				if err != nil {
					b.Fatal(err)
				}
			}

			b.ReportMetric(
				float64(count)*float64(b.N)/
					b.Elapsed().Seconds(),
				"postings/sec",
			)
		})
	}
}

func BenchmarkCorpusPostingsCodec(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)
	terms, _ := idx.CodecData(snapshot.Access{})

	type entry struct {
		postings []index.Posting
		encoded  []byte
	}

	entries := make([]entry, 0, idx.VocabularySize())

	var totalPostings int64
	var totalCompressed int64
	var maxPostings int
	var maxEncoded int

	for _, postings := range terms {
		encoded, err := Encode(nil, postings)

		if err != nil {
			b.Fatal(err)
		}

		entries = append(entries, entry{
			postings: postings,
			encoded:  encoded,
		})

		totalPostings += int64(len(postings))
		totalCompressed += int64(len(encoded))

		maxPostings = max(maxPostings, len(postings))
		maxEncoded = max(maxEncoded, len(encoded))
	}

	if totalPostings == 0 {
		b.Fatal("empty corpus")
	}

	rawBytes := totalPostings * 8

	report := func(b *testing.B) {
		b.ReportMetric(
			float64(totalPostings),
			"postings/op",
		)

		b.ReportMetric(
			float64(totalPostings)*float64(b.N)/
				b.Elapsed().Seconds(),
			"postings/sec",
		)

		b.ReportMetric(
			float64(rawBytes)/1048576,
			"raw-MiB",
		)

		b.ReportMetric(
			float64(totalCompressed)/1048576,
			"compressed-MiB",
		)

		b.ReportMetric(
			float64(rawBytes)/float64(totalCompressed),
			"compression-ratio",
		)

		b.ReportMetric(
			100*(1-float64(totalCompressed)/float64(rawBytes)),
			"reduction-pct",
		)

		b.ReportMetric(
			float64(totalCompressed)/float64(totalPostings),
			"B/posting",
		)
	}

	b.Run("Encode", func(b *testing.B) {
		buffer := make([]byte, 0, maxEncoded)

		b.ReportAllocs()
		b.SetBytes(rawBytes)

		for b.Loop() {
			for _, entry := range entries {
				encoded, err := Encode(
					buffer[:0],
					entry.postings,
				)

				if err != nil {
					b.Fatal(err)
				}

				buffer = encoded
			}
		}

		report(b)
	})

	b.Run("DecodeReuse", func(b *testing.B) {
		buffer := make([]index.Posting, 0, maxPostings)

		b.ReportAllocs()
		b.SetBytes(rawBytes)

		for b.Loop() {
			for _, entry := range entries {
				decoded, err := DecodeInto(
					buffer[:0],
					entry.encoded,
					len(entry.postings),
				)

				if err != nil {
					b.Fatal(err)
				}

				buffer = decoded
			}
		}

		report(b)
	})

	b.Run("DecodeAllocate", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(rawBytes)

		for b.Loop() {
			for _, entry := range entries {
				_, err := Decode(
					entry.encoded,
					len(entry.postings),
				)

				if err != nil {
					b.Fatal(err)
				}
			}
		}

		report(b)
	})
}
