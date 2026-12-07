package corpuscheck

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	storage "search-engine/internal/corpus"
)

func TestCorpusCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "documents.jsonl")
	s, err := storage.NewExclusiveStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.Save(storage.Document{URL: "https://example.com/", Text: "unique document"})
	if err != nil || !saved {
		t.Fatalf("save: %v %v", saved, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Run(path, 1, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := Run(path, 2, io.Discard); err == nil {
		t.Fatal("accepted insufficient corpus")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("{"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Run(path, 1, io.Discard); err == nil {
		t.Fatal("accepted torn record")
	}
}
