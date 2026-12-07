package postings

import (
	"testing"

	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func TestCorpusPostingByteDistribution(t *testing.T) {
	idx, _ := indextest.LoadCorpus(t)
	terms, _ := idx.CodecData(snapshot.Access{})

	var total uint64
	var fastPath uint64
	var gapSingleByte uint64
	var frequencySingleByte uint64

	var gapSizes [6]uint64
	var frequencySizes [6]uint64

	for _, postings := range terms {
		var previous uint32

		for _, posting := range postings {
			gap := posting.DocID - previous
			frequency := posting.Frequency

			gapSize := Uint32EncodedSize(gap)
			frequencySize := Uint32EncodedSize(frequency)

			gapSizes[gapSize]++
			frequencySizes[frequencySize]++

			total++

			if gapSize == 1 {
				gapSingleByte++
			}

			if frequencySize == 1 {
				frequencySingleByte++
			}

			if gapSize == 1 && frequencySize == 1 {
				fastPath++
			}

			previous = posting.DocID
		}
	}

	if total == 0 {
		t.Fatal("empty corpus")
	}

	percentage := func(count uint64) float64 {
		return 100 * float64(count) / float64(total)
	}

	t.Logf("total postings: %d", total)

	t.Logf(
		"fast-path postings: %d (%.2f%%)",
		fastPath,
		percentage(fastPath),
	)

	t.Logf(
		"single-byte gaps: %d (%.2f%%)",
		gapSingleByte,
		percentage(gapSingleByte),
	)

	t.Logf(
		"single-byte frequencies: %d (%.2f%%)",
		frequencySingleByte,
		percentage(frequencySingleByte),
	)

	for size := 1; size <= 5; size++ {
		t.Logf(
			"bytes=%d gaps=%d frequencies=%d",
			size,
			gapSizes[size],
			frequencySizes[size],
		)
	}
}
