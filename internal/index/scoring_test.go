package index

import (
	"math"
	"reflect"
	"testing"
)

func TestLogarithmicTF(t *testing.T) {
	tests := []struct {
		frequency uint32
		expected  float64
	}{
		{0, 0},
		{1, 1},
		{2, 1 + math.Log(2)},
		{10, 1 + math.Log(10)},
		{100, 1 + math.Log(100)},
	}

	for _, tt := range tests {
		got := LogarithmicTF(tt.frequency)

		if math.Abs(got-tt.expected) > 1e-9 {
			t.Fatalf(
				"frequency %d: expected %f, got %f",
				tt.frequency,
				tt.expected,
				got,
			)
		}
	}
}

func TestInverseDocumentFrequency(t *testing.T) {
	tests := []struct {
		total     int
		frequency int
		expected  float64
	}{
		{0, 0, 0},
		{10, 0, 0},
		{10, 11, 0},
		{-1, 1, 0},
		{10, -1, 0},
		{100, 100, 0},
		{100, 10, math.Log(10)},
		{100, 1, math.Log(100)},
	}

	for _, tt := range tests {
		got := InverseDocumentFrequency(
			tt.total,
			tt.frequency,
		)

		if math.Abs(got-tt.expected) > 1e-9 {
			t.Fatalf(
				"expected %f, got %f",
				tt.expected,
				got,
			)
		}
	}
}

func TestTFIDF(t *testing.T) {
	expected := (1 + math.Log(3)) * math.Log(10)
	got := TFIDF(3, 100, 10)

	if math.Abs(got-expected) > 1e-9 {
		t.Fatalf("expected %f, got %f", expected, got)
	}
}

func TestSearchTFIDFRanking(t *testing.T) {
	idx := newTestIndex(t)
	results := idx.SearchTFIDF([]string{"go"})

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	if results[0].DocID != 1 {
		t.Fatal("higher-frequency document should rank first")
	}

	if results[0].Score <= results[1].Score {
		t.Fatal("incorrect score ordering")
	}
}

func TestSearchTFIDFMultipleTerms(t *testing.T) {
	idx := newTestIndex(t)
	results := idx.SearchTFIDF(
		[]string{"go", "fast"},
	)

	if len(results) != 3 {
		t.Fatalf("unexpected result count: %d", len(results))
	}

	if results[0].DocID != 0 {
		t.Fatalf(
			"expected document 0 first, got %d",
			results[0].DocID,
		)
	}
}

func TestSearchTFIDFMissingTerm(t *testing.T) {
	idx := newTestIndex(t)

	if len(idx.SearchTFIDF([]string{"missing"})) != 0 {
		t.Fatal("unexpected search matches")
	}
}

func TestSearchTFIDFEmpty(t *testing.T) {
	idx := newTestIndex(t)

	if len(idx.SearchTFIDF(nil)) != 0 {
		t.Fatal("empty query returned results")
	}

	if len(New().SearchTFIDF([]string{"go"})) != 0 {
		t.Fatal("empty index returned results")
	}
}

func TestSearchTFIDFRepeatedTerms(t *testing.T) {
	idx := newTestIndex(t)

	first := idx.SearchTFIDF([]string{"go"})
	second := idx.SearchTFIDF(
		[]string{"go", "", "go", "go"},
	)

	if !reflect.DeepEqual(first, second) {
		t.Fatal("repeated terms changed ranking")
	}
}

func TestSearchTFIDFCommonTerm(t *testing.T) {
	idx := newTestIndex(t)
	results := idx.SearchTFIDF([]string{"is"})

	if len(results) != 3 {
		t.Fatal("common term matches were lost")
	}

	for i, result := range results {
		if result.Score != 0 {
			t.Fatal("expected zero IDF score")
		}

		if result.DocID != uint32(i) {
			t.Fatal("non-deterministic tie ordering")
		}
	}
}

func TestSearchTFIDFDeterministic(t *testing.T) {
	idx := newTestIndex(t)
	query := []string{"go", "fast", "is"}

	expected := idx.SearchTFIDF(query)

	for i := 0; i < 100; i++ {
		actual := idx.SearchTFIDF(query)

		if !reflect.DeepEqual(expected, actual) {
			t.Fatal("ranking changed between executions")
		}
	}
}

func BenchmarkSearchTFIDF(b *testing.B) {
	idx := newTestIndex(b)
	query := []string{"go", "fast"}

	b.ReportAllocs()

	for b.Loop() {
		idx.SearchTFIDF(query)
	}
}
