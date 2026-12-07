package indextest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/codec/gob"
	"search-engine/internal/index/internal/snapshot"
)

func LoadCorpus(
	b testing.TB,
) (*index.InvertedIndex, document.Config) {
	b.Helper()

	path := os.Getenv("SEARCH_BENCH_INDEX")

	if !filepath.IsAbs(path) {
		directory, err := os.Getwd()
		if err != nil {
			b.Fatal(err)
		}
		for {
			if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
				break
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				b.Fatal("cannot find repository root for benchmark index")
			}
			directory = parent
		}
		if path == "" {
			path = filepath.Join(directory, "data", "index", "ag-news.gob")
		} else {
			path = filepath.Join(directory, "internal", "index", path)
		}
	}

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			b.Skipf("benchmark index unavailable: %s", path)
		}

		b.Fatal(err)
	}

	defer file.Close()

	idx, cfg, err := gob.Load(file)
	if err != nil {
		b.Fatal(err)
	}

	return idx, cfg
}

func SmallIndex(t testing.TB) *index.InvertedIndex {
	t.Helper()

	idx := index.New()
	processor := document.NewProcessor(
		document.DefaultConfig(),
	)

	inputs := []string{
		"go is fast",
		"go go is concurrent",
		"rust is fast",
	}

	for _, input := range inputs {
		processed, err := processor.ProcessDocument(
			document.Document{
				Content:  input,
				Language: "en",
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		idx.AddDocument(processed)
	}

	return idx
}

func AssertEqual(
	t testing.TB,
	expected *index.InvertedIndex,
	actual *index.InvertedIndex,
) {
	t.Helper()
	expectedTerms, expectedDocs := expected.CodecData(snapshot.Access{})
	actualTerms, actualDocs := actual.CodecData(snapshot.Access{})

	if !slices.Equal(expectedDocs, actualDocs) {
		t.Fatal("document table mismatch")
	}

	if len(expectedTerms) != len(actualTerms) {
		t.Fatal("term count mismatch")
	}

	for term, postings := range expectedTerms {
		decoded, exists := actualTerms[term]

		if !exists || !slices.Equal(postings, decoded) {
			t.Fatalf("postings mismatch for %q", term)
		}
	}
}

func SampleTerms() map[string][]index.Posting {
	return map[string][]index.Posting{
		"compute": {
			{DocID: 0, Frequency: 1},
			{DocID: 2, Frequency: 3},
		},
		"computer": {
			{DocID: 1, Frequency: 2},
			{DocID: 3, Frequency: 1},
		},
		"computing": {
			{DocID: 0, Frequency: 2},
			{DocID: 4, Frequency: 3},
		},
		"検索": {
			{DocID: 2, Frequency: 1},
		},
	}
}

func SampleData() (map[string][]index.Posting, []index.Document) {
	return SampleTerms(), []index.Document{
		{URL: "https://example.com/0", Title: "Go", Length: 3},
		{URL: "https://example.com/1", Title: "Rust", Length: 2},
		{URL: "https://example.com/2", Title: "Search", Length: 4},
		{URL: "https://example.com/3", Title: "Index", Length: 1},
		{URL: "https://example.com/4", Title: "Engine", Length: 5},
	}
}

func SampleIndex() *index.InvertedIndex {
	return index.Restore(SampleData())
}
