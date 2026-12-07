package sgidx

import (
	"fmt"
	"testing"

	"search-engine/internal/index/indextest"
)

func BenchmarkCorpusBinaryLoadWorkers(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	data, err := MarshalBinary(idx, cfg)
	if err != nil {
		b.Fatal(err)
	}

	header, err := decodeBinaryHeader(data)
	if err != nil {
		b.Fatal(err)
	}

	limits := DefaultBinaryLoadLimits()

	for _, workers := range []int{1, 2, 4, 6, 8, 12, 0} {
		name := fmt.Sprintf("workers_%d", workers)

		actualWorkers := workers

		if workers == 0 {
			name = "auto"

			actualWorkers = automaticBinaryWorkers(
				header.PostingCount,
				int(header.TermCount),
			)
		}

		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))

			for b.Loop() {
				_, _, err := unmarshalBinaryWithWorkers(
					data,
					limits,
					workers,
				)

				if err != nil {
					b.Fatal(err)
				}
			}

			b.ReportMetric(
				float64(actualWorkers),
				"workers",
			)

			b.ReportMetric(
				float64(idx.DocumentCount())*
					float64(b.N)/
					b.Elapsed().Seconds(),
				"documents/sec",
			)

			b.ReportMetric(
				float64(len(data))/1048576,
				"index-MiB",
			)
		})
	}
}
