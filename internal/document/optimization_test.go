package document

import (
	"crypto/sha256"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

func referenceCleanWhitespace(s string) string { return strings.Join(strings.Fields(s), " ") }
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
