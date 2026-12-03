package document

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestTokenizer(t *testing.T) {
	tokenizer := NewTokenizer(DefaultConfig())

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "Basic",
			input:    "Go is fast",
			expected: []string{"Go", "is", "fast"},
		},
		{
			name:     "Punctuation",
			input:    "Hello, world! Go-based search.",
			expected: []string{"Hello", "world", "Go", "based", "search"},
		},
		{
			name:     "Whitespace",
			input:    "  Go\tis\nfast\r\n",
			expected: []string{"Go", "is", "fast"},
		},
		{
			name:     "Empty",
			input:    "",
			expected: []string{},
		},
		{
			name:     "SeparatorsOnly",
			input:    " !@#$%^&*() ",
			expected: []string{},
		},
		{
			name:     "Numbers",
			input:    "Go123 456 3.14",
			expected: []string{"Go123", "456", "3", "14"},
		},
		{
			name:     "Accented",
			input:    "café naïve résumé",
			expected: []string{"café", "naïve", "résumé"},
		},
		{
			name:     "Hindi",
			input:    "नमस्ते दुनिया",
			expected: []string{"नमस्ते", "दुनिया"},
		},
		{
			name:     "Japanese",
			input:    "こんにちは 世界",
			expected: []string{"こんにちは", "世界"},
		},
		{
			name:     "CombiningMarks",
			input:    "cafe\u0301",
			expected: []string{"cafe\u0301"},
		},
		{
			name:     "LeadingCombiningMark",
			input:    "\u0301hello",
			expected: []string{"hello"},
		},
		{
			name:     "Emoji",
			input:    "Go🚀Rust🔥Python",
			expected: []string{"Go", "Rust", "Python"},
		},
		{
			name:     "InvalidUTF8",
			input:    "Go\xffRust",
			expected: []string{"Go", "Rust"},
		},
		{
			name:     "UnicodeWhitespace",
			input:    "Go\u00a0Rust\u2003Python",
			expected: []string{"Go", "Rust", "Python"},
		},
		{
			name:     "PreserveCase",
			input:    "Go GO go",
			expected: []string{"Go", "GO", "go"},
		},
		{
			name:     "SingleToken",
			input:    "concurrency",
			expected: []string{"concurrency"},
		},
		{
			name:     "TechnicalTerms",
			input:    "C++ C# HTTP/2",
			expected: []string{"C", "C", "HTTP", "2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tokenizer.Tokenize(tt.input)

			if !reflect.DeepEqual(result, tt.expected) {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestTokenizerMaxLength(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxTokenLength = 5

	tokenizer := NewTokenizer(cfg)

	input := "Go hello abcdef world concurrency"

	expected := []string{"Go", "hello", "world"}
	result := tokenizer.Tokenize(input)

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestTokenizerUnicodeLength(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxTokenLength = 4

	tokenizer := NewTokenizer(cfg)

	input := "café naïve 世界"

	expected := []string{"café", "世界"}
	result := tokenizer.Tokenize(input)

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestTokenizerDefaultLimit(t *testing.T) {
	tokenizer := NewTokenizer(Config{})

	if tokenizer.maxTokenLength != DefaultConfig().MaxTokenLength {
		t.Fatalf("unexpected token limit: %d", tokenizer.maxTokenLength)
	}
}

func TestTokenizerOversizedInput(t *testing.T) {
	tokenizer := NewTokenizer(DefaultConfig())

	input := "before " + strings.Repeat("x", 100000) + " after"

	expected := []string{"before", "after"}
	result := tokenizer.Tokenize(input)

	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestTokenizerConcurrent(t *testing.T) {
	tokenizer := NewTokenizer(DefaultConfig())

	input := "Go is fast, concurrent, and efficient."
	expected := []string{
		"Go", "is", "fast", "concurrent", "and", "efficient",
	}

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result := tokenizer.Tokenize(input)

				if !reflect.DeepEqual(result, expected) {
					t.Errorf("expected %q, got %q", expected, result)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkTokenizerASCII(b *testing.B) {
	tokenizer := NewTokenizer(DefaultConfig())

	input := strings.Repeat(
		"Go is a fast, concurrent programming language. ", 1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(input)))

	for b.Loop() {
		tokenizer.Tokenize(input)
	}
}

func BenchmarkTokenizerUnicode(b *testing.B) {
	tokenizer := NewTokenizer(DefaultConfig())

	input := strings.Repeat(
		"नमस्ते दुनिया café résumé こんにちは 世界 ", 1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(input)))

	for b.Loop() {
		tokenizer.Tokenize(input)
	}
}
