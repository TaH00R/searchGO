package index

import "testing"

func BenchmarkCorpusBinaryDocuments(b *testing.B) {
	idx, _ := loadBenchmarkCorpus(b)

	documents := idx.documents

	encoded, err := encodeBinaryDocuments(nil, documents)
	if err != nil {
		b.Fatal(err)
	}

	count := len(documents)

	if count == 0 {
		b.Fatal("empty document corpus")
	}

	report := func(b *testing.B) {
		b.ReportMetric(
			float64(len(encoded))/1048576,
			"section-MiB",
		)

		b.ReportMetric(
			float64(len(encoded))/float64(count),
			"B/document",
		)

		b.ReportMetric(
			float64(count)*float64(b.N)/b.Elapsed().Seconds(),
			"documents/sec",
		)
	}

	b.Run("Encode", func(b *testing.B) {
		buffer := make([]byte, 0, len(encoded))

		b.ReportAllocs()
		b.SetBytes(int64(len(encoded)))

		for b.Loop() {
			result, err := encodeBinaryDocuments(
				buffer[:0],
				documents,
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
			_, err := decodeBinaryDocuments(
				encoded,
				uint64(count),
			)

			if err != nil {
				b.Fatal(err)
			}
		}

		report(b)
	})
}
