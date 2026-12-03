package document

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/html"
)

func TestProcessorBasic(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	raw := RawDocument{
		URL: "https://example.com/go",
		HTML: []byte(`
			<html lang="en">
				<head>
					<title>Learning Go</title>
					<meta name="description" content="Go tutorial">
				</head>
				<body>
					<nav>Home About Contact</nav>
					<main>
						<h1>Go</h1>
						<p>Go is fast and concurrent.</p>
					</main>
					<footer>Copyright</footer>
				</body>
			</html>
		`),
	}

	result, err := processor.Process(raw)

	if err != nil {
		t.Fatal(err)
	}

	doc := result.Document
	analysis := result.Analysis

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

	if doc.Content != "Go Go is fast and concurrent." {
		t.Fatalf("unexpected content: %q", doc.Content)
	}

	if !reflect.DeepEqual(doc.Headings, []string{"Go"}) {
		t.Fatalf("unexpected headings: %v", doc.Headings)
	}

	expectedTokens := []string{
		"go", "go", "is", "fast", "and", "concurrent",
	}

	expectedFrequency := map[string]uint32{
		"go":         2,
		"is":         1,
		"fast":       1,
		"and":        1,
		"concurrent": 1,
	}

	if !reflect.DeepEqual(analysis.Tokens, expectedTokens) {
		t.Fatalf("unexpected tokens: %q", analysis.Tokens)
	}

	if !reflect.DeepEqual(analysis.TermFrequency, expectedFrequency) {
		t.Fatalf("unexpected frequencies: %v", analysis.TermFrequency)
	}

	if doc.Length != 6 || analysis.Length != 6 {
		t.Fatal("unexpected document length")
	}

	if doc.Hash != Fingerprint(doc.Content) {
		t.Fatal("incorrect fingerprint")
	}
}

func TestProcessorFullAnalysis(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	processor := NewProcessor(cfg)

	raw := RawDocument{
		HTML: []byte(`
			<html lang="en">
				<body>
					<p>The searching engines are running.</p>
				</body>
			</html>
		`),
	}

	result, err := processor.Process(raw)

	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"search", "engin", "run"}

	if !reflect.DeepEqual(result.Analysis.Tokens, expected) {
		t.Fatalf("unexpected tokens: %q", result.Analysis.Tokens)
	}

	if result.Document.Length != 3 {
		t.Fatalf("unexpected length: %d", result.Document.Length)
	}
}

func TestProcessorExistingDocument(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	doc := Document{
		ID:          42,
		URL:         "https://example.com",
		Title:       "Go",
		Description: "Introduction",
		Content:     "Go is fast",
		Language:    "en",
	}

	result, err := processor.ProcessDocument(doc)

	if err != nil {
		t.Fatal(err)
	}

	if result.Document.ID != 42 {
		t.Fatal("document ID was not preserved")
	}

	if result.Document.URL != doc.URL {
		t.Fatal("document URL was not preserved")
	}

	if result.Document.Title != doc.Title {
		t.Fatal("document title was not preserved")
	}

	if result.Document.Content != doc.Content {
		t.Fatal("original content was modified")
	}

	if result.Document.Length != 3 {
		t.Fatal("incorrect document length")
	}

	if result.Document.Hash != Fingerprint(doc.Content) {
		t.Fatal("incorrect fingerprint")
	}
}

func TestProcessorEmptyHTML(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	_, err := processor.Process(RawDocument{})

	if !errors.Is(err, ErrEmptyHTML) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProcessorEmptyContent(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	_, err := processor.ProcessDocument(Document{
		Content: " \n\t ",
	})

	if !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProcessorDocumentLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxDocumentSize = 100

	processor := NewProcessor(cfg)

	_, err := processor.Process(RawDocument{
		HTML: []byte(strings.Repeat("a", 101)),
	})

	if !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProcessorNoIndexableTerms(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	_, err := processor.Process(RawDocument{
		HTML: []byte("<p>🚀🔥!!!</p>"),
	})

	if !errors.Is(err, ErrNoIndexableTerms) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProcessorAllStopWords(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true

	processor := NewProcessor(cfg)

	_, err := processor.Process(RawDocument{
		HTML: []byte(`
			<html lang="en">
				<body><p>the is a and of</p></body>
			</html>
		`),
	})

	if !errors.Is(err, ErrNoIndexableTerms) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProcessorFingerprintConsistency(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	first, err := processor.Process(RawDocument{
		URL:  "https://example.com/a",
		HTML: []byte("<main><p>Go is fast.</p></main>"),
	})

	if err != nil {
		t.Fatal(err)
	}

	second, err := processor.Process(RawDocument{
		URL: "https://example.com/b",
		HTML: []byte(`
			<nav>Navigation</nav>
			<article><p>Go is fast.</p></article>
		`),
	})

	if err != nil {
		t.Fatal(err)
	}

	if first.Document.Hash != second.Document.Hash {
		t.Fatal("identical content produced different fingerprints")
	}

	if !reflect.DeepEqual(first.Analysis, second.Analysis) {
		t.Fatal("identical content produced different analysis")
	}
}

func TestProcessorQueryConsistency(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RemoveStopWords = true
	cfg.EnableStemming = true

	processor := NewProcessor(cfg)

	result, err := processor.ProcessDocument(Document{
		Content:  "The SEARCHING engines",
		Language: "en",
	})

	if err != nil {
		t.Fatal(err)
	}

	query := processor.AnalyzeQuery(
		"The SEARCHING engines",
		"en",
	)

	if !reflect.DeepEqual(result.Analysis.Tokens, query) {
		t.Fatal("inconsistent document and query analysis")
	}
}

func TestProcessorInvariant(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	result, err := processor.ProcessDocument(Document{
		Content: "search engine search crawler engine search",
	})

	if err != nil {
		t.Fatal(err)
	}

	var total uint64

	for _, frequency := range result.Analysis.TermFrequency {
		total += uint64(frequency)
	}

	if total != uint64(result.Document.Length) {
		t.Fatal("frequency sum mismatch")
	}

	if result.Document.Length != result.Analysis.Length {
		t.Fatal("document and analysis lengths differ")
	}

	if int(result.Document.Length) != len(result.Analysis.Tokens) {
		t.Fatal("token count mismatch")
	}
}

func TestProcessorConcurrent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true
	cfg.RemoveStopWords = true

	processor := NewProcessor(cfg)

	raw := RawDocument{
		HTML: []byte(`
			<html lang="en">
				<body>
					<p>The searching engines are running.</p>
				</body>
			</html>
		`),
	}

	expectedTokens := []string{"search", "engin", "run"}

	const workers = 32
	const iterations = 100

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				result, err := processor.Process(raw)

				if err != nil {
					t.Error(err)
					return
				}

				if !reflect.DeepEqual(
					result.Analysis.Tokens,
					expectedTokens,
				) {
					t.Errorf(
						"unexpected tokens: %q",
						result.Analysis.Tokens,
					)
					return
				}

				if result.Document.Length != 3 {
					t.Error("incorrect document length")
					return
				}

				if result.Document.Hash != Fingerprint(
					result.Document.Content,
				) {
					t.Error("incorrect fingerprint")
					return
				}
			}
		}()
	}

	wg.Wait()
}

func TestProcessorDeduplicatorIntegration(t *testing.T) {
	processor := NewProcessor(DefaultConfig())
	deduplicator := NewDeduplicator()

	first, err := processor.Process(RawDocument{
		URL:  "https://example.com/a",
		HTML: []byte("<p>Go is fast.</p>"),
	})

	if err != nil {
		t.Fatal(err)
	}

	second, err := processor.Process(RawDocument{
		URL:  "https://example.com/b",
		HTML: []byte("<article>Go is fast.</article>"),
	})

	if err != nil {
		t.Fatal(err)
	}

	id, duplicate, err := deduplicator.Register(
		first.Document.Hash,
		1,
	)

	if err != nil || duplicate || id != 1 {
		t.Fatal("unexpected first registration")
	}

	id, duplicate, err = deduplicator.Register(
		second.Document.Hash,
		2,
	)

	if err != nil || !duplicate || id != 1 {
		t.Fatal("duplicate content was not detected")
	}
}

func TestProcessorNode(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	source := `
        <html lang="en">
            <head><title>Learning Go</title></head>
            <body>
                <nav>Navigation</nav>
                <main>
                    <h1>Go</h1>
                    <p>Go is concurrent.</p>
                </main>
            </body>
        </html>
    `

	root, err := html.Parse(strings.NewReader(source))

	if err != nil {
		t.Fatal(err)
	}

	result, err := processor.ProcessNode(
		root,
		"https://example.com/go",
	)

	if err != nil {
		t.Fatal(err)
	}

	expected, err := processor.Process(RawDocument{
		URL:  "https://example.com/go",
		HTML: []byte(source),
	})

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(result, expected) {
		t.Fatal("raw HTML and DOM processing produced different results")
	}
}

func TestProcessorNilNode(t *testing.T) {
	processor := NewProcessor(DefaultConfig())

	_, err := processor.ProcessNode(nil, "")

	if !errors.Is(err, ErrEmptyHTML) {
		t.Fatalf("unexpected error: %v", err)
	}
}
