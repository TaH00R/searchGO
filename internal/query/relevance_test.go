package query

import (
	"reflect"
	"testing"
)

func relevanceVocabulary() *Vocabulary {
	return &Vocabulary{
		terms: []string{
			"new",
			"yoran",
			"yordani",
			"yoriko",
			"york",
			"yorkcrude",
			"yorkshir",
		},
		frequencies: []int{
			9071,
			2,
			1,
			3,
			4000,
			1,
			150,
		},
	}
}

func TestVocabularyFrequency(t *testing.T) {
	v := relevanceVocabulary()

	if got := v.Frequency("york"); got != 4000 {
		t.Fatalf("got %d, want 4000", got)
	}

	if got := v.Frequency("missing"); got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
}

func TestRankedPrefix(t *testing.T) {
	v := relevanceVocabulary()

	got := v.RankedPrefix("yor", 3)

	want := []Completion{
		{"york", 4000},
		{"yorkshir", 150},
		{"yoriko", 3},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRelevantPrefix(t *testing.T) {
	v := relevanceVocabulary()

	got := v.RelevantPrefix("yor", 8)
	want := []string{"york"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRelevantExpansion(t *testing.T) {
	v := relevanceVocabulary()

	got := v.Expand([]string{"new", "yor"})

	want := [][]string{
		{"new"},
		{"york"},
	}

	if !reflect.DeepEqual(got.Groups, want) {
		t.Fatalf("got %v, want %v", got.Groups, want)
	}

	if !got.Expanded {
		t.Fatal("expected expansion")
	}
}

func TestComparableCompletions(t *testing.T) {
	v := &Vocabulary{
		terms: []string{
			"bank",
			"banker",
			"banking",
			"bankrupt",
		},
		frequencies: []int{
			1000,
			300,
			800,
			5,
		},
	}

	got := v.RelevantPrefix("ban", 8)

	want := []string{
		"bank",
		"banking",
		"banker",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankedPrefixTie(t *testing.T) {
	v := &Vocabulary{
		terms:       []string{"apple", "apply"},
		frequencies: []int{100, 100},
	}

	got := v.RankedPrefix("app", 1)

	want := []Completion{
		{"apple", 100},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankedPrefixInvalid(t *testing.T) {
	v := relevanceVocabulary()

	if got := v.RankedPrefix("", 8); len(got) != 0 {
		t.Fatal("expected no completions")
	}

	if got := v.RankedPrefix("yor", 0); len(got) != 0 {
		t.Fatal("expected no completions")
	}

	if got := v.RankedPrefix("zzz", 8); len(got) != 0 {
		t.Fatal("expected no completions")
	}
}
