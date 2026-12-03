package document

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestExtractorBasic(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		URL: "https://example.com/go",
		HTML: []byte(`
			<html lang="en">
				<head>
					<title>Learning Go</title>
					<meta name="description" content="Go tutorial">
				</head>
				<body>
					<nav>Home About Login</nav>
					<main>
						<h1>Go Concurrency</h1>
						<p>Goroutines are lightweight.</p>
						<h2>Channels</h2>
						<p>Channels enable communication.</p>
					</main>
					<footer>Copyright 2026</footer>
				</body>
			</html>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.URL != raw.URL {
		t.Fatalf("unexpected URL: %q", doc.URL)
	}

	if doc.Title != "Learning Go" {
		t.Fatalf("unexpected title: %q", doc.Title)
	}

	if doc.Description != "Go tutorial" {
		t.Fatalf("unexpected description: %q", doc.Description)
	}

	if doc.Language != "en" {
		t.Fatalf("unexpected language: %q", doc.Language)
	}

	expectedHeadings := []string{
		"Go Concurrency",
		"Channels",
	}

	if !reflect.DeepEqual(doc.Headings, expectedHeadings) {
		t.Fatalf("unexpected headings: %v", doc.Headings)
	}

	expectedContent := "Go Concurrency Goroutines are lightweight. Channels Channels enable communication."

	if doc.Content != expectedContent {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorBoilerplate(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<body>
				<nav>Navigation noise</nav>
				<script>Script noise</script>
				<style>Style noise</style>
				<div hidden>Hidden noise</div>
				<div aria-hidden="true">Decorative noise</div>
				<p>Useful content.</p>
				<footer>Footer noise</footer>
			</body>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Useful content." {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorInlineElements(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<p>Go<em>lang</em></p>
			<p>Hello <strong>world</strong>!</p>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Golang Hello world!" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorMetadataFallback(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<head>
				<meta property="og:description" content="Fallback description">
			</head>
			<body>
				<h1>Fallback title</h1>
				<p>Some content.</p>
			</body>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Title != "Fallback title" {
		t.Fatalf("unexpected title: %q", doc.Title)
	}

	if doc.Description != "Fallback description" {
		t.Fatalf("unexpected description: %q", doc.Description)
	}
}

func TestExtractorMetadataPriority(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<head>
				<meta property="og:description" content="Fallback">
				<meta name="description" content="Primary">
			</head>
			<body><p>Content</p></body>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Description != "Primary" {
		t.Fatalf("unexpected description: %q", doc.Description)
	}
}

func TestExtractorMainPriority(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<body>
				<article>Secondary content</article>
				<main>Primary content</main>
			</body>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Primary content" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorArticleFallback(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<body>
				<main></main>
				<article>Article content</article>
				<aside>Sidebar</aside>
			</body>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Article content" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorUnicode(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<html lang="hi">
				<body>
					<p>नमस्ते दुनिया</p>
					<p>こんにちは世界</p>
					<p>café</p>
				</body>
			</html>
		`),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "नमस्ते दुनिया こんにちは世界 café" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}

	if doc.Language != "hi" {
		t.Fatalf("unexpected language: %q", doc.Language)
	}
}

func TestExtractorEntities(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte("<p>Go &amp; Rust &lt;C++&gt;</p>"),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Go & Rust <C++>" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorMalformedHTML(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte("<div><p>Hello<p>World"),
	}

	doc, err := extractor.Extract(raw)
	if err != nil {
		t.Fatal(err)
	}

	if doc.Content != "Hello World" {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
}

func TestExtractorEmptyHTML(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	for _, input := range []string{"", " ", "\n\t"} {
		_, err := extractor.Extract(RawDocument{
			HTML: []byte(input),
		})

		if !errors.Is(err, ErrEmptyHTML) {
			t.Fatalf("expected ErrEmptyHTML, got %v", err)
		}
	}
}

func TestExtractorEmptyContent(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<html>
				<head><title>Title only</title></head>
				<body>
					<script>Nothing useful</script>
					<nav>Navigation</nav>
				</body>
			</html>
		`),
	}

	_, err := extractor.Extract(raw)

	if !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("expected ErrEmptyContent, got %v", err)
	}
}

func TestExtractorDocumentLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxDocumentSize = 100

	extractor := NewExtractor(cfg)

	raw := RawDocument{
		HTML: []byte(strings.Repeat("a", 101)),
	}

	_, err := extractor.Extract(raw)

	if !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("expected ErrDocumentTooLarge, got %v", err)
	}
}

func TestExtractorConcurrent(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	raw := RawDocument{
		HTML: []byte(`
			<h1>Concurrent extraction</h1>
			<p>Go is concurrent.</p>
		`),
	}

	const workers = 32
	const iterations = 100

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				doc, err := extractor.Extract(raw)
				if err != nil {
					t.Error(err)
					return
				}

				if doc.Content != "Concurrent extraction Go is concurrent." {
					t.Errorf("unexpected content: %q", doc.Content)
					return
				}
			}
		}()
	}

	wg.Wait()
}
