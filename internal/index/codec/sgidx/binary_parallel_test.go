package sgidx

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
	postingscodec "search-engine/internal/index/postings"
)

func TestBinaryParallelRoundTrip(t *testing.T) {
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
			decoded, err := decodeBinaryPostingsParallel(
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

func TestBinaryParallelEmpty(t *testing.T) {
	for _, workers := range []int{1, 2, 4, 8} {
		decoded, err := decodeBinaryPostingsParallel(
			nil, nil, 0, 0, workers,
		)

		if err != nil {
			t.Fatal(err)
		}

		if decoded == nil || len(decoded) != 0 {
			t.Fatal("invalid empty map")
		}
	}
}

func TestBinaryParallelPartition(t *testing.T) {
	tasks := make([]binaryPostingTask, 100)

	position := 0

	for i := range tasks {
		count := (i % 13) + 1

		tasks[i] = binaryPostingTask{
			arenaStart: position,
			arenaEnd:   position + count,
		}

		position += count
	}

	for _, workers := range []int{0, 1, 2, 4, 8, 12, 100, 200} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			ranges := partitionBinaryPostingTasks(
				tasks,
				workers,
			)

			expected := min(max(workers, 1), len(tasks))

			if len(ranges) != expected {
				t.Fatalf(
					"expected %d ranges, got %d",
					expected,
					len(ranges),
				)
			}

			next := 0

			for _, work := range ranges {
				if work.start != next ||
					work.end <= work.start ||
					work.end > len(tasks) {
					t.Fatalf("invalid range: %+v", work)
				}

				next = work.end
			}

			if next != len(tasks) {
				t.Fatal("tasks were omitted")
			}
		})
	}
}

func TestBinaryParallelInvalidDocumentID(t *testing.T) {
	terms := map[string][]index.Posting{
		"first":  {{DocID: 0, Frequency: 1}},
		"second": {{DocID: 100, Frequency: 1}},
	}

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	_, err = decodeBinaryPostingsParallel(
		encoded,
		entries,
		count,
		10,
		4,
	)

	if !errors.Is(err, ErrDocumentID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBinaryParallelInvalidReferences(t *testing.T) {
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
			"InvalidOffset",
			func(entries []binaryTermEntry) {
				entries[0].Offset = 1000
			},
		},
		{
			"InvalidLength",
			func(entries []binaryTermEntry) {
				entries[0].Length = 1000
			},
		},
		{
			"InvalidCount",
			func(entries []binaryTermEntry) {
				entries[0].Count = 1000
			},
		},
		{
			"ZeroCount",
			func(entries []binaryTermEntry) {
				entries[0].Count = 0
			},
		},
		{
			"DuplicateTerm",
			func(entries []binaryTermEntry) {
				entries[1].Term = entries[0].Term
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modified := slices.Clone(entries)
			tt.mutate(modified)

			_, err := decodeBinaryPostingsParallel(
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

func TestBinaryParallelCorruptedPayload(t *testing.T) {
	terms := map[string][]index.Posting{
		"first":  {{DocID: 0, Frequency: 1}},
		"second": {{DocID: 1, Frequency: 1}},
	}

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	encoded[1] = 0

	_, err = decodeBinaryPostingsParallel(
		encoded,
		entries,
		count,
		2,
		2,
	)

	if !errors.Is(err, postingscodec.ErrPostingFrequency) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBinaryParallelArenaIsolation(t *testing.T) {
	terms := indextest.SampleTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(nil, terms, entries)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryPostingsParallel(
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
		t.Fatal("adjacent arena region corrupted")
	}
}

func TestCorpusBinaryParallelEquivalence(t *testing.T) {
	idx, _ := indextest.LoadCorpus(t)
	terms, _ := idx.CodecData(snapshot.Access{})

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil,
		terms,
		entries,
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{1, 2, 4, 8, 12} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			decoded, err := decodeBinaryPostingsParallel(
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

func FuzzBinaryParallelDecode(f *testing.F) {
	f.Add([]byte{0, 1, 1, 1})
	f.Add([]byte{0, 0, 1, 1})
	f.Add([]byte{0xff, 1, 0xff, 1})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) != 4 {
			return
		}

		entries := []binaryTermEntry{
			{
				Term:   "first",
				Count:  1,
				Offset: 0,
				Length: 2,
			},
			{
				Term:   "second",
				Count:  1,
				Offset: 2,
				Length: 2,
			},
		}

		sequential, sequentialErr := decodeBinaryPostings(
			data,
			entries,
			2,
			128,
		)

		parallel, parallelErr := decodeBinaryPostingsParallel(
			data,
			entries,
			2,
			128,
			2,
		)

		if (sequentialErr == nil) != (parallelErr == nil) {
			t.Fatal("decoder acceptance mismatch")
		}

		if sequentialErr != nil {
			return
		}

		for term, expected := range sequential {
			if !slices.Equal(expected, parallel[term]) {
				t.Fatalf("postings mismatch for %q", term)
			}
		}
	})
}
