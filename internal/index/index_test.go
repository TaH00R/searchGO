package index

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	"search-engine/internal/document"
)

func newTestIndex(t testing.TB) *InvertedIndex {
	t.Helper()

	idx := New()
	processor := document.NewProcessor(
		document.DefaultConfig(),
	)

	inputs := []string{
		"go is fast",
		"go go is concurrent",
		"rust is fast",
	}

	for _, input := range inputs {
		processed, err := processor.ProcessDocument(
			document.Document{
				Content:  input,
				Language: "en",
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		idx.AddDocument(processed)
	}

	return idx
}

func TestIndexStatistics(t *testing.T) {
	idx := newTestIndex(t)
	stats := idx.Statistics()

	if stats.DocumentCount != 3 {
		t.Fatalf("unexpected document count: %d", stats.DocumentCount)
	}

	if stats.VocabularySize != 5 {
		t.Fatalf("unexpected vocabulary size: %d", stats.VocabularySize)
	}

	if stats.TotalTokens != 10 {
		t.Fatalf("unexpected token count: %d", stats.TotalTokens)
	}

	if stats.TotalPostings != 9 {
		t.Fatalf("unexpected posting count: %d", stats.TotalPostings)
	}

	if math.Abs(stats.AverageDocLength-10.0/3.0) > 1e-9 {
		t.Fatalf("unexpected average length: %f", stats.AverageDocLength)
	}
}

func TestTermStatistics(t *testing.T) {
	idx := newTestIndex(t)

	tests := []struct {
		term string
		df   int
		cf   uint64
	}{
		{"go", 2, 3},
		{"is", 3, 3},
		{"fast", 2, 2},
		{"concurrent", 1, 1},
		{"rust", 1, 1},
		{"missing", 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.term, func(t *testing.T) {
			if got := idx.DocumentFrequency(tt.term); got != tt.df {
				t.Fatalf("expected DF %d, got %d", tt.df, got)
			}

			if got := idx.CollectionFrequency(tt.term); got != tt.cf {
				t.Fatalf("expected CF %d, got %d", tt.cf, got)
			}
		})
	}
}

func TestIndexEmpty(t *testing.T) {
	idx := New()

	if idx.Statistics() != (CollectionStats{}) {
		t.Fatal("nonzero statistics for empty index")
	}

	if len(idx.SearchAND([]string{"go"})) != 0 {
		t.Fatal("empty index returned AND matches")
	}

	if len(idx.SearchOR([]string{"go"})) != 0 {
		t.Fatal("empty index returned OR matches")
	}
}

func TestIndexPostings(t *testing.T) {
	idx := newTestIndex(t)

	expected := []Posting{
		{DocID: 0, Frequency: 1},
		{DocID: 1, Frequency: 2},
	}

	if !reflect.DeepEqual(idx.terms["go"], expected) {
		t.Fatalf("unexpected postings: %v", idx.terms["go"])
	}
}

func TestSearchAND(t *testing.T) {
	idx := newTestIndex(t)

	tests := []struct {
		name  string
		terms []string
		want  []uint32
	}{
		{"SingleTerm", []string{"go"}, []uint32{0, 1}},
		{"TwoTerms", []string{"go", "fast"}, []uint32{0}},
		{"CommonTerm", []string{"is"}, []uint32{0, 1, 2}},
		{"ThreeTerms", []string{"go", "is", "fast"}, []uint32{0}},
		{"NoIntersection", []string{"go", "rust"}, nil},
		{"MissingTerm", []string{"go", "missing"}, nil},
		{"RepeatedTerm", []string{"go", "go"}, []uint32{0, 1}},
		{"EmptyQuery", nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := idx.SearchAND(tt.terms)

			if len(got) == 0 && len(tt.want) == 0 {
				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestSearchOR(t *testing.T) {
	idx := newTestIndex(t)

	tests := []struct {
		name  string
		terms []string
		want  []uint32
	}{
		{"SingleTerm", []string{"go"}, []uint32{0, 1}},
		{"TwoTerms", []string{"go", "rust"}, []uint32{0, 1, 2}},
		{"Overlap", []string{"go", "fast"}, []uint32{0, 1, 2}},
		{"MissingTerm", []string{"go", "missing"}, []uint32{0, 1}},
		{"NoMatches", []string{"missing"}, nil},
		{"RepeatedTerm", []string{"go", "go"}, []uint32{0, 1}},
		{"EmptyQuery", nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := idx.SearchOR(tt.terms)

			if len(got) == 0 && len(tt.want) == 0 {
				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestIndexDocument(t *testing.T) {
	idx := newTestIndex(t)

	doc, ok := idx.Document(1)

	if !ok || doc.Length != 4 {
		t.Fatalf("unexpected document: %+v", doc)
	}

	if _, ok := idx.Document(100); ok {
		t.Fatal("invalid document ID accepted")
	}
}

func TestIndexBuild(t *testing.T) {
	source := strings.NewReader(
		`{"title":"First","text":"go is fast","language":"en"}` + "\n" +
			`{"title":"Second","text":"rust is fast","language":"en"}` + "\n" +
			`{"title":"Duplicate","text":"go is fast","language":"en"}` + "\n" +
			`{"title":"Empty","text":"","language":"en"}` + "\n",
	)

	idx, stats, err := Build(
		source,
		document.DefaultConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := BuildStats{
		Read:       4,
		Indexed:    2,
		Duplicates: 1,
		Empty:      1,
	}

	if stats != expected {
		t.Fatalf("expected %+v, got %+v", expected, stats)
	}

	if idx.DocumentCount() != 2 {
		t.Fatal("incorrect document count")
	}
}

func TestIndexBuildMalformedJSON(t *testing.T) {
	source := strings.NewReader(`{"text":`)

	_, _, err := Build(
		source,
		document.DefaultConfig(),
	)

	if err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestIndexSerialization(t *testing.T) {
	idx := newTestIndex(t)
	cfg := document.DefaultConfig()

	var buffer bytes.Buffer

	if err := idx.Save(&buffer, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, loadedConfig, err := Load(&buffer)

	if err != nil {
		t.Fatal(err)
	}

	if loadedConfig != cfg {
		t.Fatal("configuration changed during serialization")
	}

	if !reflect.DeepEqual(idx.terms, loaded.terms) {
		t.Fatal("posting lists changed during serialization")
	}

	if !reflect.DeepEqual(idx.documents, loaded.documents) {
		t.Fatal("documents changed during serialization")
	}

	if idx.Statistics() != loaded.Statistics() {
		t.Fatal("statistics changed during serialization")
	}

	query := []string{"go", "fast"}

	if !reflect.DeepEqual(
		idx.SearchAND(query),
		loaded.SearchAND(query),
	) {
		t.Fatal("AND results changed during serialization")
	}

	if !reflect.DeepEqual(
		idx.SearchOR(query),
		loaded.SearchOR(query),
	) {
		t.Fatal("OR results changed during serialization")
	}
}

func TestIndexLoadInvalidData(t *testing.T) {
	_, _, err := Load(
		strings.NewReader("invalid index"),
	)

	if err == nil {
		t.Fatal("invalid index accepted")
	}
}
