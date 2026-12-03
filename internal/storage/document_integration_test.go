package storage

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"search-engine/internal/document"
)

func TestDocumentMetadataRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "documents.jsonl")
	s, err := NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	legacy := Document{URL: "https://example.com/old", Text: "Old content"}
	processed, err := document.NewProcessor(document.DefaultConfig()).Process(document.RawDocument{URL: "https://example.com/new", HTML: []byte(`<html lang="en"><main><h1>Go</h1><p>Go is fast.</p></main></html>`)})
	if err != nil {
		t.Fatal(err)
	}
	d := processed.Document
	current := Document{URL: d.URL, Title: d.Title, Text: d.Content, Headings: d.Headings, Language: d.Language, Length: d.Length, Fingerprint: hex.EncodeToString(d.Hash[:])}
	for _, doc := range []Document{legacy, current} {
		ok, err := s.Save(doc)
		if err != nil || !ok {
			t.Fatalf("save: %v %v", ok, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenRecoveredStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Count() != 2 {
		t.Fatal("incorrect recovered count")
	}
	ok, err := reopened.Save(current)
	if err != nil || ok {
		t.Fatalf("duplicate accepted: %v %v", ok, err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	var old, got Document
	if err := decoder.Decode(&old); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if old.Length != 0 || old.Fingerprint != "" {
		t.Fatal("legacy fields changed")
	}
	if got.ID != 2 || got.Length != current.Length || got.Language != current.Language || got.Fingerprint != current.Fingerprint || !reflect.DeepEqual(got.Headings, current.Headings) {
		t.Fatalf("metadata lost: %+v", got)
	}
}
