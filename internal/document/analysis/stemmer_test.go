package analysis

import (
	"reflect"
	"strconv"
	"sync"
	"testing"
)

func TestStemmer(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	tests := []struct {
		input    string
		expected string
	}{
		{"running", "run"},
		{"runs", "run"},
		{"connected", "connect"},
		{"connecting", "connect"},
		{"connection", "connect"},
		{"connections", "connect"},
		{"studies", "studi"},
		{"studying", "studi"},
		{"ponies", "poni"},
		{"caresses", "caress"},
		{"searching", "search"},
		{"searched", "search"},
		{"searches", "search"},
		{"engine", "engin"},
		{"engines", "engin"},
		{"programming", "program"},
		{"programmed", "program"},
		{"relational", "relat"},
		{"skies", "sky"},
		{"dying", "die"},
		{"glass", "glass"},
		{"fast", "fast"},
		{"go", "go"},
		{"", ""},
		{"12345", "12345"},
		{"http2", "http2"},
		{"café", "café"},
		{"नमस्ते", "नमस्ते"},
		{"こんにちは", "こんにちは"},
		{"世界", "世界"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := stemmer.Stem(tt.input)

			if result != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestStemmerDisabled(t *testing.T) {
	stemmer := NewStemmer(DefaultConfig())

	input := "running"

	if stemmer.Stem(input) != input {
		t.Fatal("disabled stemmer modified input")
	}

	if stemmer.Enabled() {
		t.Fatal("stemmer should be disabled")
	}
}

func TestStemmerEligibility(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"running", true},
		{"connected", true},
		{"cat", true},
		{"go", false},
		{"a", false},
		{"", false},
		{"RUNNING", false},
		{"http2", false},
		{"12345", false},
		{"café", false},
		{"नमस्ते", false},
		{"世界", false},
		{"go-lang", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if isStemEligible(tt.input) != tt.expected {
				t.Fatalf("unexpected eligibility for %q", tt.input)
			}
		})
	}
}

func TestStemmerTokens(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	tests := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "Basic",
			input:    []string{"running", "connected", "searching"},
			expected: []string{"run", "connect", "search"},
		},
		{
			name:     "Empty",
			input:    []string{},
			expected: []string{},
		},
		{
			name:     "Nil",
			input:    nil,
			expected: nil,
		},
		{
			name:     "Unchanged",
			input:    []string{"go", "fast", "cat"},
			expected: []string{"go", "fast", "cat"},
		},
		{
			name:     "ModifiedPrefix",
			input:    []string{"running", "go", "fast"},
			expected: []string{"run", "go", "fast"},
		},
		{
			name:     "ModifiedMiddle",
			input:    []string{"go", "running", "fast"},
			expected: []string{"go", "run", "fast"},
		},
		{
			name:     "ModifiedSuffix",
			input:    []string{"go", "fast", "running"},
			expected: []string{"go", "fast", "run"},
		},
		{
			name:     "Multilingual",
			input:    []string{"running", "नमस्ते", "café", "世界"},
			expected: []string{"run", "नमस्ते", "café", "世界"},
		},
		{
			name:     "PreserveDuplicates",
			input:    []string{"running", "runs", "running"},
			expected: []string{"run", "run", "run"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := stemmer.StemTokens(tt.input)

			if !reflect.DeepEqual(result, tt.expected) {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestStemmerTokensDisabled(t *testing.T) {
	stemmer := NewStemmer(DefaultConfig())

	input := []string{"running", "connected", "searching"}

	result := stemmer.StemTokens(input)

	if !reflect.DeepEqual(result, input) {
		t.Fatalf("expected unchanged input, got %q", result)
	}
}

func TestStemmerInputPreservation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	input := []string{"running", "connected", "searching"}
	original := append([]string(nil), input...)

	stemmer.StemTokens(input)

	if !reflect.DeepEqual(input, original) {
		t.Fatalf("original input was modified: %q", input)
	}
}

func TestStemmerPipelineIntegration(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true
	cfg.RemoveStopWords = true

	normalizer := NewNormalizer()
	tokenizer := NewTokenizer(cfg)
	filter := NewStopWordFilter(cfg)
	stemmer := NewStemmer(cfg)

	input := "The SEARCHING engines are CONNECTED and running."

	normalized := normalizer.Normalize(input)
	tokens := tokenizer.Tokenize(normalized)
	filtered := filter.Filter(tokens)
	result := stemmer.StemTokens(filtered)

	expected := []string{
		"search",
		"engin",
		"connect",
		"run",
	}

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestStemmerConcurrent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	input := []string{
		"running", "connected", "searching",
		"engines", "programming",
	}

	expected := []string{
		"run", "connect", "search",
		"engin", "program",
	}

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result := stemmer.StemTokens(input)

				if !reflect.DeepEqual(result, expected) {
					t.Errorf("expected %q, got %q", expected, result)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkStemmerSingle(b *testing.B) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	b.ReportAllocs()

	for b.Loop() {
		stemmer.Stem("connections")
	}
}

func BenchmarkStemmerBatch(b *testing.B) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	base := []string{
		"running", "connected", "searching",
		"engines", "programming", "studies",
	}

	tokens := make([]string, 0, len(base)*1000)

	for i := 0; i < 1000; i++ {
		tokens = append(tokens, base...)
	}

	b.ReportAllocs()

	for b.Loop() {
		stemmer.StemTokens(tokens)
	}
}

func BenchmarkStemmerDisabled(b *testing.B) {
	stemmer := NewStemmer(DefaultConfig())

	tokens := []string{
		"running", "connected", "searching",
	}

	b.ReportAllocs()

	for b.Loop() {
		stemmer.StemTokens(tokens)
	}
}

func BenchmarkStemmerParallel(b *testing.B) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true

	stemmer := NewStemmer(cfg)

	tokens := []string{
		"running", "connected", "searching",
		"engines", "programming",
	}

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			stemmer.StemTokens(tokens)
		}
	})
}

func BenchmarkStemmerVocabulary(b *testing.B) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true
	s := NewStemmer(cfg)
	for _, n := range []int{32, 256, 4096} {
		tokens := make([]string, 4096)
		for i := range tokens {
			v := i % n
			tokens[i] = "searching" + string(rune('a'+v%26)) + string(rune('a'+v/26%26)) + string(rune('a'+v/676%26))
		}
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s.StemTokens(tokens)
			}
		})
	}
}
