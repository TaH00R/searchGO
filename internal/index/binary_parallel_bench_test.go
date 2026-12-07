package index

import (
	"fmt"
	"runtime"
	"testing"
)

func BenchmarkCorpusBinaryParallel(b *testing.B) {
	idx, _ := loadBenchmarkCorpus(b)

	entries, count, size, err := buildBinaryDictionary(idx.terms)
	if err != nil {
		b.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil,
		idx.terms,
		entries,
	)

	if err != nil {
		b.Fatal(err)
	}

	documentCount := uint64(len(idx.documents))

	for _, workers := range []int{1, 2, 4, 6, 8, 12} {
		b.Run(fmt.Sprintf("workers_%d", workers), func(b *testing.B) {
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

			b.ReportMetric(
				float64(count)*float64(b.N)/
					b.Elapsed().Seconds(),
				"postings/sec",
			)

			b.ReportMetric(
				float64(size)/1048576,
				"postings-MiB",
			)

			b.ReportMetric(
				float64(workers),
				"workers",
			)

			b.ReportMetric(
				float64(runtime.GOMAXPROCS(0)),
				"logical-procs",
			)
		})
	}
}

func TestCorpusBinaryParallelDistribution(t *testing.T) {
	idx, _ := loadBenchmarkCorpus(t)

	entries, count, _, err := buildBinaryDictionary(idx.terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil,
		idx.terms,
		entries,
	)

	if err != nil {
		t.Fatal(err)
	}

	tasks, err := planBinaryPostingTasks(
		encoded,
		entries,
		count,
		uint64(len(idx.documents)),
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{2, 4, 6, 8, 12} {
		ranges := partitionBinaryPostingTasks(tasks, workers)

		minimum := int(count)
		maximum := 0

		t.Logf("workers=%d", workers)

		for i, work := range ranges {
			first := tasks[work.start]
			last := tasks[work.end-1]

			postings := last.arenaEnd - first.arenaStart

			minimum = min(minimum, postings)
			maximum = max(maximum, postings)

			t.Logf(
				"worker=%d terms=%d postings=%d",
				i,
				work.end-work.start,
				postings,
			)
		}

		average := float64(count) / float64(len(ranges))

		t.Logf(
			"min=%d max=%d avg=%.2f imbalance=%.2f%%",
			minimum,
			maximum,
			average,
			100*(float64(maximum)/average-1),
		)
	}
}
