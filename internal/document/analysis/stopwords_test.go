package analysis

import (
	"reflect"
	"sync"
	"testing"
)

func TestStopWordFilter(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	filter := NewStopWordFilter(cfg)

	tests := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "Basic",
			input:    []string{"the", "search", "engine"},
			expected: []string{"search", "engine"},
		},
		{
			name:     "MultipleStopWords",
			input:    []string{"go", "is", "a", "fast", "language"},
			expected: []string{"go", "fast", "language"},
		},
		{
			name:     "NoStopWords",
			input:    []string{"crawler", "search", "engine"},
			expected: []string{"crawler", "search", "engine"},
		},
		{
			name:     "AllStopWords",
			input:    []string{"the", "is", "a", "and"},
			expected: []string{},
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
			name:     "PreserveOrder",
			input:    []string{"go", "and", "rust", "and", "python"},
			expected: []string{"go", "rust", "python"},
		},
		{
			name:     "PreserveDuplicates",
			input:    []string{"go", "is", "go", "and", "go"},
			expected: []string{"go", "go", "go"},
		},
		{
			name:     "PreserveNegation",
			input:    []string{"not", "never", "no", "without"},
			expected: []string{"not", "never", "no", "without"},
		},
		{
			name:     "Multilingual",
			input:    []string{"the", "नमस्ते", "世界", "café"},
			expected: []string{"नमस्ते", "世界", "café"},
		},
		{
			name:     "TrailingStopWord",
			input:    []string{"search", "engine", "the"},
			expected: []string{"search", "engine"},
		},
		{
			name:     "SingleStopWord",
			input:    []string{"the"},
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filter.Filter(tt.input)

			if !reflect.DeepEqual(result, tt.expected) {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestStopWordFilterDisabled(t *testing.T) {
	filter := NewStopWordFilter(DefaultConfig())

	input := []string{"the", "search", "engine", "is", "fast"}

	result := filter.Filter(input)

	if !reflect.DeepEqual(result, input) {
		t.Fatalf("expected unchanged input, got %q", result)
	}

	if filter.Enabled() {
		t.Fatal("filter should be disabled")
	}
}

func TestStopWordFilterMembership(t *testing.T) {
	filter := NewStopWordFilter(DefaultConfig())

	for _, word := range []string{"the", "is", "and", "of"} {
		if !filter.IsStopWord(word) {
			t.Errorf("expected %q to be a stop word", word)
		}
	}

	for _, word := range []string{"crawler", "search", "golang"} {
		if filter.IsStopWord(word) {
			t.Errorf("did not expect %q to be a stop word", word)
		}
	}
}

func TestStopWordFilterCustom(t *testing.T) {
	filter := NewCustomStopWordFilter(
		true,
		[]string{"hello", "world"},
	)

	input := []string{"hello", "go", "world", "rust"}
	expected := []string{"go", "rust"}

	result := filter.Filter(input)

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestStopWordFilterCustomNormalization(t *testing.T) {
	filter := NewCustomStopWordFilter(
		true,
		[]string{
			"THE",
			"  And  ",
			"CAFE\u0301",
			"",
			"   ",
			"the",
			"multiple words",
		},
	)

	if filter.Size() != 3 {
		t.Fatalf("unexpected dictionary size: %d", filter.Size())
	}

	input := []string{"the", "and", "café", "search"}
	expected := []string{"search"}

	result := filter.Filter(input)

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestStopWordFilterCustomEmpty(t *testing.T) {
	filter := NewCustomStopWordFilter(true, nil)

	input := []string{"the", "search", "engine"}
	result := filter.Filter(input)

	if !reflect.DeepEqual(result, input) {
		t.Fatalf("expected unchanged input, got %q", result)
	}

	if filter.Size() != 0 {
		t.Fatalf("expected empty dictionary, got %d", filter.Size())
	}
}

func TestStopWordFilterDictionaryIsolation(t *testing.T) {
	words := []string{"hello", "world"}

	filter := NewCustomStopWordFilter(true, words)

	words[0] = "changed"

	if !filter.IsStopWord("hello") {
		t.Fatal("original dictionary was modified")
	}

	if filter.IsStopWord("changed") {
		t.Fatal("unexpected dictionary mutation")
	}
}

func TestStopWordFilterInputPreservation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	filter := NewStopWordFilter(cfg)

	input := []string{"the", "search", "engine", "is", "fast"}
	original := append([]string(nil), input...)

	filter.Filter(input)

	if !reflect.DeepEqual(input, original) {
		t.Fatalf("original input was modified: %q", input)
	}
}

func TestStopWordFilterPipelineIntegration(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	normalizer := NewNormalizer()
	tokenizer := NewTokenizer(cfg)
	filter := NewStopWordFilter(cfg)

	input := "THE Search Engine is FAST, and Go is concurrent!"

	normalized := normalizer.Normalize(input)
	tokens := tokenizer.Tokenize(normalized)
	result := filter.Filter(tokens)

	expected := []string{
		"search", "engine", "fast", "go", "concurrent",
	}

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestStopWordFilterConcurrent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	filter := NewStopWordFilter(cfg)

	input := []string{
		"go", "is", "fast", "and", "concurrent",
	}

	expected := []string{
		"go", "fast", "concurrent",
	}

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result := filter.Filter(input)

				if !reflect.DeepEqual(result, expected) {
					t.Errorf("expected %q, got %q", expected, result)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkStopWordFilter(b *testing.B) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	filter := NewStopWordFilter(cfg)

	base := []string{
		"the", "search", "engine", "is", "fast",
		"and", "concurrent", "with", "go",
	}

	tokens := make([]string, 0, len(base)*1000)

	for i := 0; i < 1000; i++ {
		tokens = append(tokens, base...)
	}

	b.ReportAllocs()

	for b.Loop() {
		filter.Filter(tokens)
	}
}

func BenchmarkStopWordFilterNoMatches(b *testing.B) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	filter := NewStopWordFilter(cfg)

	base := []string{
		"search", "engine", "crawler",
		"index", "concurrent", "golang",
	}

	tokens := make([]string, 0, len(base)*1000)

	for i := 0; i < 1000; i++ {
		tokens = append(tokens, base...)
	}

	b.ReportAllocs()

	for b.Loop() {
		filter.Filter(tokens)
	}
}

func BenchmarkStopWordFilterDisabled(b *testing.B) {
	filter := NewStopWordFilter(DefaultConfig())

	tokens := []string{
		"the", "search", "engine", "is", "fast",
	}

	b.ReportAllocs()

	for b.Loop() {
		filter.Filter(tokens)
	}
}
