package crawler

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStorage(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	storage, err := NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	docs := []Document{
		{
			URL:   "https://example.com/a",
			Title: "Algorithms",
			Text:  "Introduction to algorithms",
		},
		{
			URL:   "https://example.com/b",
			Title: "Graphs",
			Text:  "Introduction to graphs",
		},
		{
			URL:   "https://example.com/c",
			Title: "Duplicate",
			Text:  "Introduction to algorithms",
		},
	}

	expected := []bool{true, true, false}

	for i, doc := range docs {
		saved, err := storage.Save(doc)

		if err != nil {
			t.Fatal(err)
		}

		if saved != expected[i] {
			t.Fatalf(
				"document %d: expected %v, got %v",
				i, expected[i], saved,
			)
		}
	}

	if storage.Count() != 2 {
		t.Fatal("expected 2 unique documents")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	decoder := json.NewDecoder(file)

	count := 0

	for {
		var doc Document

		err := decoder.Decode(&doc)

		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		count++

		if doc.ID != uint64(count) {
			t.Fatal("incorrect document ID")
		}

		if doc.ContentHash != ContentHash(doc.Text) {
			t.Fatal("incorrect content hash")
		}
	}

	if count != 2 {
		t.Fatal("expected 2 stored documents")
	}
}
