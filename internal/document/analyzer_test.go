package document

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestAnalyzerBasic(t *testing.T) {
	analyzer := NewAnalyzer(DefaultConfig())

	result := analyzer.Analyze(
		"Go is fast and Go is concurrent",
		"en",
	)

	expectedTokens := []string{
		"go", "is", "fast", "and",
		"go", "is", "concurrent",
	}

	expectedFrequency := map[string]uint32{
		"go":         2,
		"is":         2,
		"fast":       1,
		"and":        1,
		"concurrent": 1,
	}

	if !reflect.DeepEqual(result.Tokens, expectedTokens) {
		t.Fatalf("unexpected tokens: %q", result.Tokens)
	}

	if !reflect.DeepEqual(result.TermFrequency, expectedFrequency) {
		t.Fatalf("unexpected frequencies: %v", result.TermFrequency)
	}

	if result.Length != 7 {
		t.Fatalf("unexpected length: %d", result.Length)
	}
}

func TestAnalyzerConfigurations(t *testing.T) {
	tests := []struct {
		name      string
		stopWords bool
		stemming  bool
		expected  []string
	}{
		{
			name:     "Default",
			expected: []string{"the", "engines", "are", "searching"},
		},
		{
			name:      "StopWordsOnly",
			stopWords: true,
			expected:  []string{"engines", "searching"},
		},
		{
			name:     "StemmingOnly",
			stemming: true,
			expected: []string{"the", "engin", "are", "search"},
		},
		{
			name:      "BothEnabled",
			stopWords: true,
			stemming:  true,
			expected:  []string{"engin", "search"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.RemoveStopWords = tt.stopWords
			cfg.EnableStemming = tt.stemming

			analyzer := NewAnalyzer(cfg)

			result := analyzer.Analyze(
				"The ENGINES are SEARCHING.",
				"en",
			)

			if !reflect.DeepEqual(result.Tokens, tt.expected) {
				t.Fatalf(
					"expected %q, got %q",
					tt.expected,
					result.Tokens,
				)
			}
		})
	}
}

func TestAnalyzerEnglishLanguage(t *testing.T) {
	tests := []struct {
		language string
		expected bool
	}{
		{"en", true},
		{"en-US", true},
		{"en-GB", true},
		{"en-IN", true},
		{"EN", true},
		{" EN-us ", true},
		{"hi", false},
		{"fr", false},
		{"de", false},
		{"ja", false},
		{"zh-CN", false},
		{"eng", false},
		{"english", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.language, func(t *testing.T) {
			if isEnglishLanguage(tt.language) != tt.expected {
				t.Fatalf(
					"unexpected language classification: %q",
					tt.language,
				)
			}
		})
	}
}

func TestAnalyzerNonEnglish(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	tests := []struct {
		language string
		input    string
		expected []string
	}{
		{
			"fr",
			"Les connections",
			[]string{"les", "connections"},
		},
		{
			"hi",
			"नमस्ते दुनिया",
			[]string{"नमस्ते", "दुनिया"},
		},
		{
			"ja",
			"こんにちは 世界",
			[]string{"こんにちは", "世界"},
		},
		{
			"",
			"The engines are running",
			[]string{"the", "engines", "are", "running"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.language, func(t *testing.T) {
			result := analyzer.Analyze(tt.input, tt.language)

			if !reflect.DeepEqual(result.Tokens, tt.expected) {
				t.Fatalf(
					"expected %q, got %q",
					tt.expected,
					result.Tokens,
				)
			}
		})
	}
}

func TestAnalyzerTermFrequency(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	result := analyzer.Analyze(
		"running runs running searching searched",
		"en",
	)

	expected := map[string]uint32{
		"run":    3,
		"search": 2,
	}

	if !reflect.DeepEqual(result.TermFrequency, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			result.TermFrequency,
		)
	}

	if result.Length != 5 {
		t.Fatalf("unexpected length: %d", result.Length)
	}
}

func TestAnalyzerEmpty(t *testing.T) {
	analyzer := NewAnalyzer(DefaultConfig())

	for _, input := range []string{"", "   ", "!@#$%^&*"} {
		result := analyzer.Analyze(input, "en")

		if len(result.Tokens) != 0 {
			t.Fatalf("unexpected tokens: %q", result.Tokens)
		}

		if len(result.TermFrequency) != 0 {
			t.Fatalf("unexpected frequencies: %v", result.TermFrequency)
		}

		if result.Length != 0 {
			t.Fatalf("unexpected length: %d", result.Length)
		}
	}
}

func TestAnalyzerAllStopWords(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	analyzer := NewAnalyzer(cfg)

	result := analyzer.Analyze(
		"the is a and of",
		"en",
	)

	if result.Length != 0 ||
		len(result.Tokens) != 0 ||
		len(result.TermFrequency) != 0 {
		t.Fatalf("unexpected analysis: %+v", result)
	}
}

func TestAnalyzerTokenLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxTokenLength = 4

	analyzer := NewAnalyzer(cfg)

	result := analyzer.Analyze(
		"Go CAFE\u0301 concurrency Rust",
		"en",
	)

	expected := []string{"go", "café", "rust"}

	if !reflect.DeepEqual(result.Tokens, expected) {
		t.Fatalf("expected %q, got %q", expected, result.Tokens)
	}
}

func TestAnalyzerInvalidUTF8(t *testing.T) {
	analyzer := NewAnalyzer(DefaultConfig())

	result := analyzer.Analyze("Go\xffRust", "en")

	expected := []string{"go", "rust"}

	if !reflect.DeepEqual(result.Tokens, expected) {
		t.Fatalf("expected %q, got %q", expected, result.Tokens)
	}
}

func TestAnalyzerDocument(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	doc := Document{
		ID:          1,
		URL:         "https://example.com",
		Title:       "Search Engines",
		Description: "An introduction to searching",
		Headings:    []string{"Search Engines"},
		Content:     "Search engines are searching",
		Language:    "en",
	}

	result := analyzer.AnalyzeDocument(doc)

	expectedTokens := []string{
		"search", "engin", "search",
	}

	expectedFrequency := map[string]uint32{
		"search": 2,
		"engin":  1,
	}

	if !reflect.DeepEqual(result.Tokens, expectedTokens) {
		t.Fatalf("unexpected tokens: %q", result.Tokens)
	}

	if !reflect.DeepEqual(result.TermFrequency, expectedFrequency) {
		t.Fatalf("unexpected frequencies: %v", result.TermFrequency)
	}

	if result.Length != 3 {
		t.Fatalf("unexpected length: %d", result.Length)
	}
}

func TestAnalyzerQuery(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	result := analyzer.AnalyzeQuery(
		"The CONNECTING engines",
		"en",
	)

	expected := []string{"connect", "engin"}

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestAnalyzerQueryConsistency(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	input := "The SEARCHING engines are connected."

	documentResult := analyzer.Analyze(input, "en")
	queryResult := analyzer.AnalyzeQuery(input, "en")

	if !reflect.DeepEqual(documentResult.Tokens, queryResult) {
		t.Fatal("document and query analysis are inconsistent")
	}
}

func TestAnalyzerInvariant(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	inputs := []string{
		"Go is fast and Go is concurrent",
		"The searching engines are running",
		"running runs running",
		"the is and a",
		"नमस्ते दुनिया",
		"Go\xffRust",
		"",
	}

	for _, input := range inputs {
		result := analyzer.Analyze(input, "en")

		var total uint64

		for _, count := range result.TermFrequency {
			total += uint64(count)
		}

		if total != uint64(result.Length) {
			t.Fatalf("frequency sum mismatch for %q", input)
		}

		if int(result.Length) != len(result.Tokens) {
			t.Fatalf("token length mismatch for %q", input)
		}
	}
}

func TestAnalyzerResultIsolation(t *testing.T) {
	analyzer := NewAnalyzer(DefaultConfig())

	first := analyzer.Analyze("go search engine", "en")

	first.Tokens[0] = "modified"
	first.TermFrequency["go"] = 100

	second := analyzer.Analyze("go search engine", "en")

	if second.Tokens[0] != "go" {
		t.Fatal("token results share mutable state")
	}

	if second.TermFrequency["go"] != 1 {
		t.Fatal("frequency results share mutable state")
	}
}

func TestAnalyzerConcurrent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	input := "The searching engines are running and searching."

	expectedTokens := []string{
		"search", "engin", "run", "search",
	}

	expectedFrequency := map[string]uint32{
		"search": 2,
		"engin":  1,
		"run":    1,
	}

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result := analyzer.Analyze(input, "en")

				if !reflect.DeepEqual(result.Tokens, expectedTokens) {
					t.Errorf("unexpected tokens: %q", result.Tokens)
					return
				}

				if !reflect.DeepEqual(
					result.TermFrequency,
					expectedFrequency,
				) {
					t.Errorf(
						"unexpected frequencies: %v",
						result.TermFrequency,
					)
					return
				}

				if result.Length != 4 {
					t.Errorf("unexpected length: %d", result.Length)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkAnalyzer(b *testing.B) {
	input := strings.Repeat(
		"The searching engines are running concurrently. ",
		100,
	)

	configurations := []struct {
		name      string
		stopWords bool
		stemming  bool
	}{
		{"Default", false, false},
		{"StopWords", true, false},
		{"Stemming", false, true},
		{"Full", true, true},
	}

	for _, tc := range configurations {
		b.Run(tc.name, func(b *testing.B) {
			cfg := DefaultConfig()
			cfg.RemoveStopWords = tc.stopWords
			cfg.EnableStemming = tc.stemming

			analyzer := NewAnalyzer(cfg)

			b.ReportAllocs()
			b.SetBytes(int64(len(input)))
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				analyzer.Analyze(input, "en")
			}
		})
	}
}

func BenchmarkAnalyzerParallel(b *testing.B) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	input := strings.Repeat(
		"The searching engines are running concurrently. ",
		100,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			analyzer.Analyze(input, "en")
		}
	})
}

func BenchmarkAnalyzerQuery(b *testing.B) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	analyzer := NewAnalyzer(cfg)

	query := "Fast concurrent searching engines"

	b.ReportAllocs()

	for b.Loop() {
		analyzer.AnalyzeQuery(query, "en")
	}
}
