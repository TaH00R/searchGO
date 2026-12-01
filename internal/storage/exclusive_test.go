package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExclusiveStorageCreation(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	storage, err := NewExclusiveStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	saved, err := storage.Save(Document{
		URL:  "https://example.com/",
		Text: "A unique test document",
	})

	if err != nil || !saved {
		t.Fatal("document save failed", err)
	}

	if err := storage.Sync(); err != nil {
		t.Fatal(err)
	}

	if storage.Count() != 1 {
		t.Fatal("incorrect document count")
	}
}

func TestExclusiveStoragePreservesExistingFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	original := []byte("important existing documents\n")

	if err := os.WriteFile(
		path,
		original,
		0644,
	); err != nil {
		t.Fatal(err)
	}

	storage, err := NewExclusiveStorage(path)

	if err == nil {
		storage.Close()
		t.Fatal("existing output file was accepted")
	}

	contents, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if string(contents) != string(original) {
		t.Fatal("existing output was modified")
	}
}
