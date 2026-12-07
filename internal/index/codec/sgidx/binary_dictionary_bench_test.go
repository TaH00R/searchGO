package sgidx

import (
	"testing"

	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func BenchmarkCorpusBinaryDictionary(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, size, err := buildBinaryDictionary(
		terms,
	)

	if err != nil {
		b.Fatal(err)
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		b.Fatal(err)
	}

	var rawTermBytes int
	var suffixBytes int
	var previous string

	for _, entry := range entries {
		rawTermBytes += len(entry.Term)

		prefix := sharedPrefixLength(previous, entry.Term)
		suffixBytes += len(entry.Term) - prefix

		previous = entry.Term
	}

	report := func(b *testing.B) {
		b.ReportMetric(
			float64(len(entries)),
			"terms/op",
		)

		b.ReportMetric(
			float64(len(encoded))/1048576,
			"dictionary-MiB",
		)

		b.ReportMetric(
			float64(len(encoded))/float64(len(entries)),
			"B/term",
		)

		b.ReportMetric(
			100*(1-float64(suffixBytes)/float64(rawTermBytes)),
			"prefix-reduction-pct",
		)
	}

	b.Run("Build", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			_, _, _, err := buildBinaryDictionary(terms)
			if err != nil {
				b.Fatal(err)
			}
		}

		report(b)
	})

	b.Run("Encode", func(b *testing.B) {
		buffer := make([]byte, 0, len(encoded))

		b.ReportAllocs()
		b.SetBytes(int64(len(encoded)))

		for b.Loop() {
			result, err := encodeBinaryDictionary(
				buffer[:0], entries,
			)

			if err != nil {
				b.Fatal(err)
			}

			buffer = result
		}

		report(b)
	})

	b.Run("Decode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(encoded)))

		for b.Loop() {
			_, err := decodeBinaryDictionary(
				encoded,
				uint64(len(entries)),
				count,
				size,
			)

			if err != nil {
				b.Fatal(err)
			}
		}

		report(b)
	})
}

func BenchmarkCorpusBinaryPostings(b *testing.B) {
	idx, _ := indextest.LoadCorpus(b)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, size, err := buildBinaryDictionary(
		terms,
	)

	if err != nil {
		b.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil, terms, entries,
	)

	if err != nil {
		b.Fatal(err)
	}

	report := func(b *testing.B) {
		b.ReportMetric(
			float64(count),
			"postings/op",
		)

		b.ReportMetric(
			float64(count)*float64(b.N)/
				b.Elapsed().Seconds(),
			"postings/sec",
		)

		b.ReportMetric(
			float64(size)/1048576,
			"postings-MiB",
		)
	}

	b.Run("Encode", func(b *testing.B) {
		buffer := make([]byte, 0, len(encoded))

		b.ReportAllocs()
		b.SetBytes(int64(count) * 8)

		for b.Loop() {
			result, err := encodeBinaryPostings(
				buffer[:0],
				terms,
				entries,
			)

			if err != nil {
				b.Fatal(err)
			}

			buffer = result
		}

		report(b)
	})

	b.Run("DecodeArena", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(count) * 8)

		for b.Loop() {
			_, err := decodeBinaryPostings(
				encoded,
				entries,
				count,
				uint64(idx.DocumentCount()),
			)

			if err != nil {
				b.Fatal(err)
			}
		}

		report(b)
	})
}
