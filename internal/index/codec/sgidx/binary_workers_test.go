package sgidx

import (
	"fmt"
	"testing"

	"search-engine/internal/index/indextest"
)

func TestBinaryWorkerSelection(t *testing.T) {
	tests := []struct {
		name       string
		postings   uint64
		terms      int
		processors int
		want       int
	}{
		{"Empty", 0, 0, 12, 1},
		{"Small", 1000, 100, 12, 1},
		{"BelowThreshold", 399999, 1000, 12, 1},
		{"TwoWorkers", 400000, 1000, 12, 2},
		{"FourWorkers", 800000, 1000, 12, 4},
		{"EightWorkers", 1600000, 1000, 12, 8},
		{"AGNews", 1973542, 48514, 12, 8},
		{"SingleProcessor", 2000000, 1000, 1, 1},
		{"FourProcessors", 2000000, 1000, 4, 4},
		{"SingleTerm", 2000000, 1, 12, 1},
		{"TwoTerms", 2000000, 2, 12, 2},
		{"MaximumWorkers", 100000000, 100000, 64, 8},
		{"InvalidProcessors", 2000000, 1000, 0, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectBinaryWorkers(
				tt.postings,
				tt.terms,
				tt.processors,
			)

			if got != tt.want {
				t.Fatalf(
					"expected %d workers, got %d",
					tt.want,
					got,
				)
			}
		})
	}
}

func TestCorpusBinaryWorkerEquivalence(t *testing.T) {
	idx, cfg := indextest.LoadCorpus(t)

	data, err := MarshalBinary(idx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	limits := DefaultBinaryLoadLimits()

	for _, workers := range []int{0, 1, 2, 4, 6, 8, 12} {
		t.Run(fmt.Sprintf("workers_%d", workers), func(t *testing.T) {
			decoded, decodedConfig, err :=
				unmarshalBinaryWithWorkers(
					data,
					limits,
					workers,
				)

			if err != nil {
				t.Fatal(err)
			}

			if decodedConfig != cfg {
				t.Fatal("configuration mismatch")
			}

			indextest.AssertEqual(t, idx, decoded)
		})
	}
}
