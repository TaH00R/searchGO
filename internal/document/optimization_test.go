package document

import (
	"crypto/sha256"
	"golang.org/x/net/html"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func referenceCleanWhitespace(s string) string { return strings.Join(strings.Fields(s), " ") }
func referenceNormalize(s string) string {
	return referenceCleanWhitespace(norm.NFC.String(cases.Fold().String(strings.ToValidUTF8(s, " "))))
}
func referenceTokens(s string, limit int) []string {
	out := []string{}
	start, n := -1, 0
	for i, r := range s {
		base := unicode.IsLetter(r) || unicode.IsNumber(r)
		if start < 0 {
			if base {
				start, n = i, 1
			}
			continue
		}
		if base || unicode.IsMark(r) {
			n++
			continue
		}
		if n <= limit {
			out = append(out, s[start:i])
		}
		start, n = -1, 0
	}
	if start >= 0 && n <= limit {
		out = append(out, s[start:])
	}
	return out
}
func FuzzWhitespaceEquivalence(f *testing.F) {
	for _, s := range []string{"", "Go is fast", "  Go\t is fast\n", "\u00a0Go\u2003Rust", "नमस्ते दुनिया", "Go\xffRust", "\xff\xfe", "\u200b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := cleanWhitespace(s), referenceCleanWhitespace(s); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})
}
func FuzzNormalizerEquivalence(f *testing.F) {
	n := NewNormalizer()
	for _, s := range []string{"", "GO IS FAST", "Straße Σ ς", "CAFE\u0301", "İ I ı i", "Go\xffRust", "नमस्ते दुनिया"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := n.Normalize(s), referenceNormalize(s); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})
}
func FuzzTokenizer(f *testing.F) {
	for _, s := range []string{"", "Go C++ 123", "नमस्ते दुनिया", "Go\xffRust", "cafe\u0301", "\u0301a", strings.Repeat("a", 129)} {
		f.Add(s)
	}
	tokenizer := NewTokenizer(DefaultConfig())
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := tokenizer.Tokenize(s), referenceTokens(s, 128); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q want %q", got, want)
		}
	})
}
func FuzzFingerprintEquivalence(f *testing.F) {
	for _, s := range []string{"", "Go is fast", " Go\tRust ", "cafe\u0301", "Go\xffRust"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		want := sha256.Sum256([]byte(referenceCleanWhitespace(norm.NFC.String(strings.ToValidUTF8(s, " ")))))
		if Fingerprint(s) != want {
			t.Fatal("fingerprint changed")
		}
	})
}
func TestOptimizationASCII(t *testing.T) {
	n := NewNormalizer()
	for i := 0; i < 128; i++ {
		s := "Go" + string(rune(i)) + "Rust"
		if cleanWhitespace(s) != referenceCleanWhitespace(s) || n.Normalize(s) != referenceNormalize(s) {
			t.Fatalf("ASCII byte %d", i)
		}
	}
}
func TestStemmerCacheEquivalence(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true
	s := NewStemmer(cfg)
	tokens := strings.Fields(strings.Repeat("running connected engines café go searches ", 100))
	for i := 0; i < 300; i++ {
		tokens = append(tokens, "running"+string(rune('a'+i/26))+string(rune('a'+i%26)))
	}
	original := append([]string(nil), tokens...)
	want := make([]string, len(tokens))
	for i, v := range tokens {
		want[i] = s.Stem(v)
	}
	if !reflect.DeepEqual(s.StemTokens(tokens), want) || !reflect.DeepEqual(tokens, original) {
		t.Fatal("cache changed stemming behavior")
	}
}
func TestMetadataProcessingParity(t *testing.T) {
	for _, full := range []bool{false, true} {
		cfg := DefaultConfig()
		cfg.EnableStemming = full
		cfg.RemoveStopWords = full
		p := NewProcessor(cfg)
		for _, source := range []string{`<html lang="en"><main><h1>Search engines</h1><p>Running and searching</p></main></html>`, `<main></main><article>Go café</article>`, `<main>!!!</main>`, `<body></body>`} {
			root, err := html.Parse(strings.NewReader(source))
			if err != nil {
				t.Fatal(err)
			}
			full, err1 := p.ProcessNode(root, "https://example.com")
			meta, err2 := p.ProcessNodeMetadata(root, "https://example.com")
			if (err1 == nil) != (err2 == nil) || (err1 != nil && err1.Error() != err2.Error()) || !reflect.DeepEqual(full.Document, meta) {
				t.Fatalf("metadata mismatch: %v %v", err1, err2)
			}
		}
	}
}
func TestExtractorDefaultDocumentLimit(t *testing.T) {
	if NewExtractor(Config{}).maxDocumentSize != DefaultConfig().MaxDocumentSize {
		t.Fatal("incorrect default limit")
	}
}
func BenchmarkWhitespace(b *testing.B) {
	for _, v := range []struct{ name, text string }{{"CanonicalASCII", strings.Repeat("Go is fast ", 1000) + "Go"}, {"NonCanonicalASCII", strings.Repeat("Go  is\tfast\n", 1000)}, {"CanonicalUnicode", strings.Repeat("नमस्ते दुनिया café ", 1000) + "Go"}, {"NonCanonicalUnicode", strings.Repeat("नमस्ते\u2003दुनिया  café\n", 1000)}} {
		for _, impl := range []struct {
			name string
			fn   func(string) string
		}{{"Reference", referenceCleanWhitespace}, {"Optimized", cleanWhitespace}} {
			b.Run(v.name+"/"+impl.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(v.text)))
				for i := 0; i < b.N; i++ {
					impl.fn(v.text)
				}
			})
		}
	}
}
