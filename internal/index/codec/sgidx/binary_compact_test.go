package sgidx

import (
	"fmt"
	"slices"
	"testing"

	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func TestBinaryCompactRoundTrip(t *testing.T) {
	terms := indextest.SampleTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{1, 2, 4, 8, 12, 32} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			decoded, err := decodeBinaryPostingsCompact(
				encoded,
				entries,
				count,
				5,
				workers,
			)

			if err != nil {
				t.Fatal(err)
			}

			if len(decoded) != len(terms) {
				t.Fatal("term count mismatch")
			}

			for term, expected := range terms {
				if !slices.Equal(decoded[term], expected) {
					t.Fatalf("postings mismatch for %q", term)
				}

				if cap(decoded[term]) != len(decoded[term]) {
					t.Fatal("unrestricted arena capacity")
				}
			}
		})
	}
}

func TestBinaryCompactEmpty(t *testing.T) {
	for _, workers := range []int{1, 2, 4, 8} {
		decoded, err := decodeBinaryPostingsCompact(
			nil,
			nil,
			0,
			0,
			workers,
		)

		if err != nil {
			t.Fatal(err)
		}

		if decoded == nil || len(decoded) != 0 {
			t.Fatal("invalid empty map")
		}
	}
}

func TestBinaryCompactRanges(t *testing.T) {
	terms := indextest.SampleTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{0, 1, 2, 4, 8, 32} {
		ranges, err := planBinaryCompactRanges(
			encoded,
			entries,
			count,
			5,
			workers,
		)

		if err != nil {
			t.Fatal(err)
		}

		expected := min(max(workers, 1), len(entries))

		if len(ranges) != expected {
			t.Fatalf("expected %d ranges, got %d",
				expected, len(ranges))
		}

		nextTerm := 0
		nextArena := 0

		for _, work := range ranges {
			if work.termStart != nextTerm ||
				work.arenaStart != nextArena ||
				work.termEnd <= work.termStart ||
				work.arenaEnd <= work.arenaStart {
				t.Fatalf("invalid range: %+v", work)
			}

			nextTerm = work.termEnd
			nextArena = work.arenaEnd
		}

		if nextTerm != len(entries) ||
			uint64(nextArena) != count {
			t.Fatal("incomplete range coverage")
		}
	}
}

func TestBinaryCompactInvalidReferences(t *testing.T) {
	terms := indextest.SampleTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		mutate func([]binaryTermEntry)
	}{
		{
			"Offset",
			func(e []binaryTermEntry) {
				e[0].Offset++
			},
		},
		{
			"Length",
			func(e []binaryTermEntry) {
				e[0].Length++
			},
		},
		{
			"Count",
			func(e []binaryTermEntry) {
				e[0].Count = 0
			},
		},
		{
			"Duplicate",
			func(e []binaryTermEntry) {
				e[1].Term = e[0].Term
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modified := slices.Clone(entries)

			tt.mutate(modified)

			_, err := decodeBinaryPostingsCompact(
				encoded,
				modified,
				count,
				5,
				4,
			)

			if err == nil {
				t.Fatal("expected decoding failure")
			}
		})
	}
}

func TestBinaryCompactArenaIsolation(t *testing.T) {
	terms := indextest.SampleTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryPostingsCompact(
		encoded,
		entries,
		count,
		5,
		4,
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := slices.Clone(decoded["computer"])

	decoded["compute"] = append(
		decoded["compute"],
		index.Posting{DocID: 4, Frequency: 1},
	)

	if !slices.Equal(decoded["computer"], expected) {
		t.Fatal("arena isolation failure")
	}
}

func TestCorpusBinaryCompactEquivalence(t *testing.T) {
	idx, _ := indextest.LoadCorpus(t)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{1, 2, 4, 6, 8, 12} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			decoded, err := decodeBinaryPostingsCompact(
				encoded,
				entries,
				count,
				uint64(idx.DocumentCount()),
				workers,
			)

			if err != nil {
				t.Fatal(err)
			}

			if len(decoded) != idx.VocabularySize() {
				t.Fatal("term count mismatch")
			}

			for term, expected := range terms {
				if !slices.Equal(decoded[term], expected) {
					t.Fatalf("postings mismatch for %q", term)
				}
			}
		})
	}
}

func FuzzBinaryCompactDecode(f *testing.F) {
	f.Add([]byte{0, 1, 1, 1})
	f.Add([]byte{0, 0, 1, 1})
	f.Add([]byte{255, 255, 255, 255})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) != 4 {
			return
		}

		entries := []binaryTermEntry{
			{"first", 1, 0, 2},
			{"second", 1, 2, 2},
		}

		expected, expectedErr := decodeBinaryPostingsParallel(
			data, entries, 2, 128, 2,
		)

		actual, actualErr := decodeBinaryPostingsCompact(
			data, entries, 2, 128, 2,
		)

		if (expectedErr == nil) != (actualErr == nil) {
			t.Fatal("decoder acceptance mismatch")
		}

		if expectedErr != nil {
			return
		}

		for term, postings := range expected {
			if !slices.Equal(actual[term], postings) {
				t.Fatalf("postings mismatch for %q", term)
			}
		}
	})
}
