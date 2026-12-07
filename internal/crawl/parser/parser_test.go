package parser

import (
	"reflect"
	"testing"
)

func TestParseMetadataAndText(t *testing.T) {
	doc, err := Parse([]byte(`<html><head><title>Example &amp; Test</title><meta content="A description" name="DESCRIPTION"><style>hidden</style></head><body> Hello <script>secret</script><noscript>fallback</noscript><a href="/next">Next</a><p>World</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Example & Test" || doc.Description != "A description" || doc.Text != "Hello Next World" || !reflect.DeepEqual(doc.Links, []string{"/next"}) {
		t.Fatalf("unexpected parsed document: %+v", doc)
	}
}
func TestParseEmpty(t *testing.T) {
	doc, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "" || len(doc.Links) != 0 {
		t.Fatalf("unexpected document: %+v", doc)
	}
}
func TestParseMalformed(t *testing.T) {
	doc, err := Parse([]byte(`<p>First<p>Second<a href="/a">Third`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "First Second Third" || !reflect.DeepEqual(doc.Links, []string{"/a"}) {
		t.Fatalf("unexpected document: %+v", doc)
	}
}

func TestExtractLinksFromDOM(t *testing.T) {
	root, err := ParseDOM([]byte(`<nav><a href="/nav">Nav</a></nav><main><a href="/article">Article</a></main><footer><a href="/contact"></a></footer>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := ExtractLinks(root); !reflect.DeepEqual(got, []string{"/nav", "/article", "/contact"}) {
		t.Fatalf("unexpected links: %v", got)
	}
	if len(ExtractLinks(nil)) != 0 {
		t.Fatal("nil DOM produced links")
	}
}
