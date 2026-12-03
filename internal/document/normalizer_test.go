package document

import (
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func TestNormalizer(t *testing.T) {
	normalizer := NewNormalizer()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Basic",
			input:    "Hello World",
			expected: "hello world",
		},
		{
			name:     "Uppercase",
			input:    "GO RUST PYTHON",
			expected: "go rust python",
		},
		{
			name:     "MixedCase",
			input:    "GoLaNg SeArCh EnGiNe",
			expected: "golang search engine",
		},
		{
			name:     "Empty",
			input:    "",
			expected: "",
		},
		{
			name:     "WhitespaceOnly",
			input:    " \t\n\r ",
			expected: "",
		},
		{
			name:     "Whitespace",
			input:    "  Go   is\tfast\nand\r\nconcurrent  ",
			expected: "go is fast and concurrent",
		},
		{
			name:     "UnicodeWhitespace",
			input:    "Go\u00a0Rust\u2003Python",
			expected: "go rust python",
		},
		{
			name:     "ComposedUnicode",
			input:    "CAFÉ",
			expected: "café",
		},
		{
			name:     "DecomposedUnicode",
			input:    "CAFE\u0301",
			expected: "café",
		},
		{
			name:     "GermanCaseFolding",
			input:    "Straße STRASSE",
			expected: "strasse strasse",
		},
		{
			name:     "GreekCaseFolding",
			input:    "Σ σ ς",
			expected: "σ σ σ",
		},
		{
			name:     "Hindi",
			input:    "नमस्ते दुनिया",
			expected: "नमस्ते दुनिया",
		},
		{
			name:     "Japanese",
			input:    "こんにちは 世界",
			expected: "こんにちは 世界",
		},
		{
			name:     "PreserveAccents",
			input:    "Résumé Café Año",
			expected: "résumé café año",
		},
		{
			name:     "PreservePunctuation",
			input:    "HELLO, WORLD!",
			expected: "hello, world!",
		},
		{
			name:     "PreserveNumbers",
			input:    "Go123 456 3.14",
			expected: "go123 456 3.14",
		},
		{
			name:     "InvalidUTF8",
			input:    "Go\xffRust",
			expected: "go rust",
		},
		{
			name:     "MultipleInvalidBytes",
			input:    "Go\xff\xfe\xfdRust",
			expected: "go rust",
		},
		{
			name:     "Emoji",
			input:    "GO 🚀 RUST",
			expected: "go 🚀 rust",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizer.Normalize(tt.input)

			if result != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}

			if !utf8.ValidString(result) {
				t.Fatal("normalized output contains invalid UTF-8")
			}

			if !norm.NFC.IsNormalString(result) {
				t.Fatal("normalized output is not NFC")
			}
		})
	}
}

func TestNormalizerCanonicalEquivalence(t *testing.T) {
	normalizer := NewNormalizer()

	first := normalizer.Normalize("CAFÉ")
	second := normalizer.Normalize("cafe\u0301")

	if first != second {
		t.Fatalf("expected equivalent results, got %q and %q", first, second)
	}
}

func TestNormalizerIdempotence(t *testing.T) {
	normalizer := NewNormalizer()

	inputs := []string{
		"HELLO WORLD",
		"  Go    Rust  ",
		"CAFE\u0301",
		"Straße",
		"नमस्ते दुनिया",
		"Go\xffRust",
		"Σ σ ς",
	}

	for _, input := range inputs {
		first := normalizer.Normalize(input)
		second := normalizer.Normalize(first)

		if first != second {
			t.Fatalf("normalization is not idempotent: %q != %q", first, second)
		}
	}
}

func TestNormalizerTokenizerIntegration(t *testing.T) {
	normalizer := NewNormalizer()
	tokenizer := NewTokenizer(DefaultConfig())

	input := "GO, Straße, CAFE\u0301, नमस्ते दुनिया!"

	normalized := normalizer.Normalize(input)
	tokens := tokenizer.Tokenize(normalized)

	expected := []string{
		"go",
		"strasse",
		"café",
		"नमस्ते",
		"दुनिया",
	}

	if !reflect.DeepEqual(tokens, expected) {
		t.Fatalf("expected %q, got %q", expected, tokens)
	}
}

func TestNormalizerTokenLengthIntegration(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxTokenLength = 4

	normalizer := NewNormalizer()
	tokenizer := NewTokenizer(cfg)

	input := "CAFE\u0301"

	tokens := tokenizer.Tokenize(normalizer.Normalize(input))

	expected := []string{"café"}

	if !reflect.DeepEqual(tokens, expected) {
		t.Fatalf("expected %q, got %q", expected, tokens)
	}
}

func TestNormalizerConcurrent(t *testing.T) {
	normalizer := NewNormalizer()

	input := "  GO   Straße CAFE\u0301 नमस्ते  "
	expected := "go strasse café नमस्ते"

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result := normalizer.Normalize(input)

				if result != expected {
					t.Errorf("expected %q, got %q", expected, result)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkNormalizerASCII(b *testing.B) {
	normalizer := NewNormalizer()

	input := strings.Repeat(
		"GO is a Fast, Concurrent Programming Language. ", 1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(input)))

	for b.Loop() {
		normalizer.Normalize(input)
	}
}

func BenchmarkNormalizerUnicode(b *testing.B) {
	normalizer := NewNormalizer()

	input := strings.Repeat(
		"Straße CAFÉ cafe\u0301 नमस्ते दुनिया こんにちは ", 1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(input)))

	for b.Loop() {
		normalizer.Normalize(input)
	}
}
