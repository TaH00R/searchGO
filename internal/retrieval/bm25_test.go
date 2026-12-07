package retrieval

import (
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
)

func TestBM25Config(t *testing.T) {
	valid := []BM25Config{
		DefaultBM25Config(),
		{K1: 0, B: 0},
		{K1: 2, B: 1},
	}

	for _, cfg := range valid {
		if err := cfg.Validate(); err != nil {
			t.Fatalf("valid configuration rejected: %v", err)
		}
	}

	invalid := []BM25Config{
		{K1: -1, B: 0.75},
		{K1: 1.2, B: -1},
		{K1: 1.2, B: 1.1},
		{K1: math.NaN(), B: 0.75},
		{K1: math.Inf(1), B: 0.75},
		{K1: 1.2, B: math.NaN()},
		{K1: 1.2, B: math.Inf(1)},
	}

	for _, cfg := range invalid {
		if cfg.Validate() == nil {
			t.Fatalf("invalid configuration accepted: %+v", cfg)
		}
	}
}

func TestBM25IDF(t *testing.T) {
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
		{100, 10, math.Log1p(90.5 / 10.5)},
		{100, 100, math.Log1p(0.5 / 100.5)},
		{100, 1, math.Log1p(99.5 / 1.5)},
	}

	for _, tt := range tests {
		got := BM25IDF(tt.total, tt.frequency)

		if math.Abs(got-tt.expected) > 1e-12 {
			t.Fatalf("expected %f, got %f", tt.expected, got)
		}
	}
}

func TestBM25IDFRarity(t *testing.T) {
	rare := BM25IDF(1000, 1)
	common := BM25IDF(1000, 900)

	if rare <= common {
		t.Fatal("rare term must have greater IDF")
	}
}

func TestBM25TermScore(t *testing.T) {
	cfg := DefaultBM25Config()

	got := BM25TermScore(2, 40, 40, 3, cfg)
	expected := 3.0 * 4.4 / 3.2

	if math.Abs(got-expected) > 1e-12 {
		t.Fatalf("expected %f, got %f", expected, got)
	}

	if BM25TermScore(0, 40, 40, 3, cfg) != 0 {
		t.Fatal("zero frequency produced nonzero score")
	}

	if BM25TermScore(2, 40, 0, 3, cfg) != 0 {
		t.Fatal("zero average length produced nonzero score")
	}
}

func TestBM25FrequencySaturation(t *testing.T) {
	cfg := DefaultBM25Config()

	score1 := BM25TermScore(1, 100, 100, 1, cfg)
	score2 := BM25TermScore(2, 100, 100, 1, cfg)
	score10 := BM25TermScore(10, 100, 100, 1, cfg)
	score100 := BM25TermScore(100, 100, 100, 1, cfg)

	if !(score1 < score2 &&
		score2 < score10 &&
		score10 < score100) {
		t.Fatal("scores must increase with frequency")
	}

	if score100 >= cfg.K1+1 {
		t.Fatal("frequency score exceeded saturation bound")
	}

	if score100-score10 >= score2-score1 {
		t.Fatal("diminishing returns were not observed")
	}
}

func TestBM25LengthNormalization(t *testing.T) {
	cfg := DefaultBM25Config()

	short := BM25TermScore(4, 40, 100, 1, cfg)
	long := BM25TermScore(4, 400, 100, 1, cfg)

	if short <= long {
		t.Fatal("shorter focused document should rank higher")
	}
}

func TestBM25NoLengthNormalization(t *testing.T) {
	cfg := BM25Config{K1: 1.2, B: 0}

	short := BM25TermScore(4, 40, 100, 1, cfg)
	long := BM25TermScore(4, 400, 100, 1, cfg)

	if short != long {
		t.Fatal("document length affected score with b=0")
	}
}

func TestBM25ZeroK1(t *testing.T) {
	cfg := BM25Config{K1: 0, B: 0.75}

	first := BM25TermScore(1, 40, 100, 2, cfg)
	second := BM25TermScore(20, 400, 100, 2, cfg)

	if first != 2 || second != 2 {
		t.Fatal("k1=0 should reduce scoring to term presence")
	}
}

func newTestBM25Ranker(t testing.TB) *BM25Ranker {
	t.Helper()

	ranker, err := NewBM25Ranker(
		indextest.SmallIndex(t),
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return ranker
}

func TestBM25RankerConstruction(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	if math.Abs(
		ranker.AverageDocumentLength()-10.0/3.0,
	) > 1e-12 {
		t.Fatal("incorrect average document length")
	}

	if len(ranker.normalization) != 3 {
		t.Fatal("incorrect normalization array length")
	}

	if _, err := NewBM25Ranker(
		nil,
		DefaultBM25Config(),
	); err == nil {
		t.Fatal("nil index accepted")
	}

	if _, err := NewBM25Ranker(
		index.New(),
		BM25Config{K1: -1},
	); err == nil {
		t.Fatal("invalid configuration accepted")
	}
}

func TestBM25Ranking(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	results := ranker.Search([]string{"go"})

	if len(results) != 2 {
		t.Fatalf("unexpected result count: %d", len(results))
	}

	if results[0].DocID != 1 {
		t.Fatal("higher frequency document should rank first")
	}

	if results[0].Score <= results[1].Score {
		t.Fatal("incorrect ranking order")
	}
}

func TestBM25MultipleTerms(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	results := ranker.Search([]string{"go", "fast"})

	if len(results) != 3 {
		t.Fatal("incorrect OR retrieval count")
	}

	if results[0].DocID != 0 {
		t.Fatal("document matching both terms should rank first")
	}
}

func TestBM25FocusedDocument(t *testing.T) {
	idx := index.New()
	processor := document.NewProcessor(document.DefaultConfig())

	inputs := []string{
		"go go search engine",
		"go go " + strings.Repeat("database storage ", 100),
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

	ranker, err := NewBM25Ranker(idx, DefaultBM25Config())

	if err != nil {
		t.Fatal(err)
	}

	results := ranker.Search([]string{"go"})

	if len(results) != 2 || results[0].DocID != 0 {
		t.Fatal("shorter focused document should rank first")
	}
}

func TestBM25ReferenceEquivalence(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	terms := []string{"go", "fast", "is"}

	results := ranker.Search(terms)

	for _, result := range results {
		doc, _ := ranker.index.Document(result.DocID)
		expected := 0.0

		for _, term := range terms {
			postings := ranker.index.Postings(term)
			idf := BM25IDF(
				ranker.documentCount,
				postings.Len(),
			)

			for i := 0; i < postings.Len(); i++ {
				posting := postings.At(i)
				if posting.DocID == result.DocID {
					expected += BM25TermScore(
						posting.Frequency,
						doc.Length,
						ranker.averageLength,
						idf,
						ranker.config,
					)
				}
			}
		}

		if math.Abs(result.Score-expected) > 1e-12 {
			t.Fatalf(
				"doc %d: expected %f, got %f",
				result.DocID,
				expected,
				result.Score,
			)
		}
	}
}

func TestBM25Empty(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	if len(ranker.Search(nil)) != 0 {
		t.Fatal("empty query returned results")
	}

	if len(ranker.Search([]string{"missing"})) != 0 {
		t.Fatal("missing term returned results")
	}

	empty, err := NewBM25Ranker(index.New(), DefaultBM25Config())

	if err != nil {
		t.Fatal(err)
	}

	if len(empty.Search([]string{"go"})) != 0 {
		t.Fatal("empty index returned results")
	}
}

func TestBM25RepeatedTerms(t *testing.T) {
	ranker := newTestBM25Ranker(t)

	first := ranker.Search([]string{"go"})
	second := ranker.Search([]string{"go", "", "go", "go"})

	if !reflect.DeepEqual(first, second) {
		t.Fatal("repeated query terms changed ranking")
	}
}

func TestBM25Deterministic(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	query := []string{"go", "fast", "is"}

	expected := ranker.Search(query)

	for i := 0; i < 100; i++ {
		actual := ranker.Search(query)

		if !reflect.DeepEqual(expected, actual) {
			t.Fatal("ranking is not deterministic")
		}
	}
}

func TestBM25Concurrent(t *testing.T) {
	ranker := newTestBM25Ranker(t)
	query := []string{"go", "fast"}

	expected := ranker.Search(query)

	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 1000; j++ {
				actual := ranker.Search(query)

				if !reflect.DeepEqual(expected, actual) {
					t.Error("concurrent search returned incorrect results")
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkSearchBM25(b *testing.B) {
	ranker := newTestBM25Ranker(b)
	query := []string{"go", "fast"}

	b.ReportAllocs()

	for b.Loop() {
		ranker.Search(query)
	}
}

func BenchmarkSearchBM25Parallel(b *testing.B) {
	ranker := newTestBM25Ranker(b)
	query := []string{"go", "fast"}

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			ranker.Search(query)
		}
	})
}
