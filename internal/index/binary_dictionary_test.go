package index

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
)

func sampleBinaryTerms() map[string][]Posting {
	return map[string][]Posting{
		"compute": {
			{0, 1},
			{2, 3},
		},
		"computer": {
			{1, 2},
			{3, 1},
		},
		"computing": {
			{0, 2},
			{4, 3},
		},
		"検索": {
			{2, 1},
		},
	}
}

func TestBinarySharedPrefix(t *testing.T) {
	tests := []struct {
		a    string
		b    string
		want int
	}{
		{"", "", 0},
		{"abc", "", 0},
		{"abc", "abc", 3},
		{"abc", "abd", 2},
		{"compute", "computer", 7},
		{"computer", "computing", 6},
		{"abc", "xyz", 0},
		{"日本", "日本語", 6},
	}

	for _, tt := range tests {
		got := sharedPrefixLength(tt.a, tt.b)

		if got != tt.want {
			t.Fatalf(
				"%q %q: expected %d, got %d",
				tt.a, tt.b, tt.want, got,
			)
		}
	}
}

func TestBinaryDictionaryRoundTrip(t *testing.T) {
	entries, count, size, err := buildBinaryDictionary(
		sampleBinaryTerms(),
	)

	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryDictionary(
		encoded,
		uint64(len(entries)),
		count,
		size,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(decoded, entries) {
		t.Fatalf("expected %v, got %v", entries, decoded)
	}
}

func TestBinaryDictionaryDeterministic(t *testing.T) {
	terms := sampleBinaryTerms()

	var reference []byte

	for i := 0; i < 100; i++ {
		entries, _, _, err := buildBinaryDictionary(terms)
		if err != nil {
			t.Fatal(err)
		}

		encoded, err := encodeBinaryDictionary(nil, entries)
		if err != nil {
			t.Fatal(err)
		}

		if i == 0 {
			reference = encoded
			continue
		}

		if !bytes.Equal(encoded, reference) {
			t.Fatal("non-deterministic dictionary")
		}
	}
}

func TestBinaryDictionaryEmpty(t *testing.T) {
	entries, count, size, err := buildBinaryDictionary(nil)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryDictionary(
		encoded, 0, count, size,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(decoded) != 0 {
		t.Fatal("expected empty dictionary")
	}
}

func TestBinaryDictionaryInvalid(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		terms    uint64
		postings uint64
		size     uint64
	}{
		{
			"ExcessiveCount",
			[]byte{0, 0, 0, 0},
			math.MaxUint64, 1, 2,
		},
		{
			"InvalidPrefix",
			[]byte{1, 1, 'a', 1, 2},
			1, 1, 2,
		},
		{
			"EmptyTerm",
			[]byte{0, 0, 1, 2},
			1, 1, 2,
		},
		{
			"ZeroPostings",
			[]byte{0, 1, 'a', 0, 0},
			1, 1, 2,
		},
		{
			"InvalidLength",
			[]byte{0, 1, 'a', 1, 1},
			1, 1, 1,
		},
		{
			"OutOfBounds",
			[]byte{0, 1, 'a', 1, 5},
			1, 1, 2,
		},
		{
			"TrailingData",
			[]byte{0, 1, 'a', 1, 2, 0},
			1, 1, 2,
		},
		{
			"Duplicate",
			[]byte{
				0, 1, 'a', 1, 2,
				1, 0, 1, 2,
			},
			2, 2, 4,
		},
		{
			"IncorrectPostingCount",
			[]byte{0, 1, 'a', 1, 2},
			1, 2, 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeBinaryDictionary(
				tt.data,
				tt.terms,
				tt.postings,
				tt.size,
			)

			if err == nil {
				t.Fatal("expected decoding failure")
			}
		})
	}
}

func TestBinaryDictionaryKnownEncoding(t *testing.T) {
	entries := []binaryTermEntry{
		{"compute", 1, 0, 2},
		{"computer", 1, 2, 2},
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	expected := []byte{
		0, 7,
		'c', 'o', 'm', 'p', 'u', 't', 'e',
		1, 2,
		7, 1, 'r', 1, 2,
	}

	if !bytes.Equal(encoded, expected) {
		t.Fatalf("expected %x, got %x", expected, encoded)
	}
}

func TestBinaryPostingsRoundTrip(t *testing.T) {
	terms := sampleBinaryTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil, terms, entries,
	)

	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryPostings(
		encoded, entries, count, 5,
	)

	if err != nil {
		t.Fatal(err)
	}

	for term, expected := range terms {
		if !slices.Equal(decoded[term], expected) {
			t.Fatalf("postings mismatch for %q", term)
		}

		if cap(decoded[term]) != len(decoded[term]) {
			t.Fatal("unrestricted arena slice capacity")
		}
	}
}

func TestBinaryPostingsArenaIsolation(t *testing.T) {
	terms := sampleBinaryTerms()

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil, terms, entries,
	)

	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryPostings(
		encoded, entries, count, 5,
	)

	if err != nil {
		t.Fatal(err)
	}

	original := slices.Clone(decoded["computer"])

	decoded["compute"] = append(
		decoded["compute"],
		Posting{DocID: 4, Frequency: 1},
	)

	if !slices.Equal(decoded["computer"], original) {
		t.Fatal("append corrupted adjacent postings")
	}
}

func TestBinaryPostingsInvalidDocumentID(t *testing.T) {
	terms := map[string][]Posting{
		"test": {{10, 1}},
	}

	entries, count, _, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryPostings(
		nil, terms, entries,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = decodeBinaryPostings(
		encoded, entries, count, 5,
	)

	if !errors.Is(err, errBinaryDocumentID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func FuzzBinaryDictionary(f *testing.F) {
	f.Add(
		[]byte{0, 1, 'a', 1, 2},
		uint64(1),
		uint64(1),
		uint64(2),
	)

	f.Add([]byte{}, uint64(0), uint64(0), uint64(0))

	f.Fuzz(func(
		t *testing.T,
		data []byte,
		terms uint64,
		postings uint64,
		size uint64,
	) {
		entries, err := decodeBinaryDictionary(
			data, terms, postings, size,
		)

		if err != nil {
			return
		}

		encoded, err := encodeBinaryDictionary(nil, entries)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryDictionary(
			encoded, terms, postings, size,
		)

		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(decoded, entries) {
			t.Fatal("dictionary round trip mismatch")
		}
	})
}

func TestBinaryDictionaryArenaAllocations(t *testing.T) {
	terms := make(map[string][]Posting, 10000)

	for i := 0; i < 10000; i++ {
		term := fmt.Sprintf("search-engine-%08d", i)

		terms[term] = []Posting{
			{DocID: 0, Frequency: 1},
		}
	}

	entries, count, size, err := buildBinaryDictionary(terms)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	allocations := testing.AllocsPerRun(20, func() {
		decoded, err := decodeBinaryDictionary(
			encoded,
			uint64(len(entries)),
			count,
			size,
		)

		if err != nil {
			panic(err)
		}

		if !slices.Equal(decoded, entries) {
			panic("dictionary mismatch")
		}
	})

	t.Logf("dictionary allocations: %.2f", allocations)

	if allocations > 32 {
		t.Fatalf(
			"dictionary allocation regression: %.2f",
			allocations,
		)
	}
}
