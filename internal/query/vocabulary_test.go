package query

import (
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func testVocabulary() *Vocabulary {
	idx := index.Restore(
		map[string][]index.Posting{
			"apple":     nil,
			"apply":     nil,
			"appliance": nil,
			"banana":    nil,
			"bank":      nil,
			"banking":   nil,
			"york":      nil,
			"yorker":    nil,
			"yorkshire": nil,
		},
		nil,
	)

	return NewVocabulary(idx)
}

func TestVocabularySize(t *testing.T) {
	v := testVocabulary()

	if v.Size() != 9 {
		t.Fatalf("expected 9 terms, got %d", v.Size())
	}
}

func TestVocabularyContains(t *testing.T) {
	v := testVocabulary()

	tests := []struct {
		term string
		want bool
	}{
		{"apple", true},
		{"york", true},
		{"yorkshire", true},
		{"yor", false},
		{"missing", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.term, func(t *testing.T) {
			if got := v.Contains(tt.term); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVocabularyPrefix(t *testing.T) {
	v := testVocabulary()

	tests := []struct {
		name   string
		prefix string
		limit  int
		want   []string
	}{
		{
			"MultipleMatches",
			"yor",
			10,
			[]string{"york", "yorker", "yorkshire"},
		},
		{
			"ExactAndPrefix",
			"york",
			10,
			[]string{"york", "yorker", "yorkshire"},
		},
		{
			"SingleMatch",
			"bana",
			10,
			[]string{"banana"},
		},
		{
			"ExpansionLimit",
			"yor",
			2,
			[]string{"york", "yorker"},
		},
		{
			"NoMatches",
			"xyz",
			10,
			nil,
		},
		{
			"EmptyPrefix",
			"",
			10,
			nil,
		},
		{
			"ZeroLimit",
			"yor",
			0,
			nil,
		},
		{
			"NegativeLimit",
			"yor",
			-1,
			nil,
		},
		{
			"BeyondVocabulary",
			"zzzz",
			10,
			nil,
		},
		{
			"BeforeVocabulary",
			"aaa",
			10,
			nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := v.Prefix(tt.prefix, tt.limit)

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVocabularyIsolation(t *testing.T) {
	v := testVocabulary()

	matches := v.Prefix("yor", 10)
	matches[0] = "corrupted"

	if !v.Contains("york") {
		t.Fatal("vocabulary was modified")
	}

	if v.Contains("corrupted") {
		t.Fatal("unexpected vocabulary mutation")
	}
}

func TestEmptyVocabulary(t *testing.T) {
	v := NewVocabulary(index.New())

	if v.Size() != 0 {
		t.Fatal("expected empty vocabulary")
	}

	if v.Contains("test") {
		t.Fatal("unexpected term")
	}

	if matches := v.Prefix("test", 10); len(matches) != 0 {
		t.Fatal("unexpected prefix matches")
	}
}
