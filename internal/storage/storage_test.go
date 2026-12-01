package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func newTestStorage(t *testing.T) (*Storage, string) {
	t.Helper()

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	storage, err := NewStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		storage.Close()
	})

	return storage, path
}

func validateStoredDocuments(
	t *testing.T,
	path string,
	expected int,
) {
	t.Helper()

	file, err := os.Open(path)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	decoder := json.NewDecoder(file)

	count := 0
	hashes := make(map[string]struct{})

	for {
		var doc Document

		err := decoder.Decode(&doc)

		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatalf("invalid JSONL: %v", err)
		}

		count++

		if doc.ID != uint64(count) {
			t.Fatalf(
				"expected ID %d, got %d",
				count,
				doc.ID,
			)
		}

		if doc.ContentHash != ContentHash(doc.Text) {
			t.Fatal("incorrect content hash")
		}

		if _, exists := hashes[doc.ContentHash]; exists {
			t.Fatal("duplicate content in output")
		}

		hashes[doc.ContentHash] = struct{}{}
	}

	if count != expected {
		t.Fatalf(
			"expected %d documents, got %d",
			expected,
			count,
		)
	}
}

func TestStorage(t *testing.T) {
	storage, path := newTestStorage(t)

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
				i,
				expected[i],
				saved,
			)
		}
	}

	if storage.Count() != 2 {
		t.Fatal("expected 2 unique documents")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, 2)
}

func TestStorageConcurrentSave(t *testing.T) {
	storage, path := newTestStorage(t)

	const workers = 32
	const documents = 100

	var wg sync.WaitGroup
	var successful atomic.Int64

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 0; j < documents; j++ {
				text := fmt.Sprintf(
					"Document %d/%d",
					id,
					j,
				)

				saved, err := storage.Save(Document{
					URL: fmt.Sprintf(
						"https://example.com/%d/%d",
						id,
						j,
					),
					Text: text,
				})

				if err != nil {
					t.Errorf("save failed: %v", err)
					continue
				}

				if !saved {
					t.Error("unique document rejected")
					continue
				}

				successful.Add(1)
			}
		}(i)
	}

	wg.Wait()

	expected := workers * documents

	if successful.Load() != int64(expected) {
		t.Fatal("incorrect successful save count")
	}

	if storage.Count() != uint64(expected) {
		t.Fatal("incorrect document count")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, expected)

	t.Logf(
		"%d workers stored %d unique documents",
		workers,
		expected,
	)
}

func TestStorageConcurrentDeduplication(t *testing.T) {
	storage, path := newTestStorage(t)

	const workers = 32

	var wg sync.WaitGroup
	var successful atomic.Int64

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			saved, err := storage.Save(Document{
				URL: fmt.Sprintf(
					"https://example.com/%d",
					id,
				),
				Text: "Identical content",
			})

			if err != nil {
				t.Errorf("save failed: %v", err)
				return
			}

			if saved {
				successful.Add(1)
			}
		}(i)
	}

	wg.Wait()

	if successful.Load() != 1 {
		t.Fatalf(
			"expected 1 successful save, got %d",
			successful.Load(),
		)
	}

	if storage.Count() != 1 {
		t.Fatal("duplicate content was accepted")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, 1)

	t.Logf(
		"%d workers produced exactly one stored document",
		workers,
	)
}

func TestStorageConcurrentAccess(t *testing.T) {
	storage, path := newTestStorage(t)

	const workers = 16
	const iterations = 100

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				text := fmt.Sprintf(
					"Worker %d document %d",
					id,
					j,
				)

				saved, err := storage.Save(Document{
					Text: text,
				})

				if err != nil || !saved {
					t.Errorf("save failed: %v", err)
					continue
				}

				hash := ContentHash(text)

				if !storage.HasContent(hash) {
					t.Error("saved hash not found")
				}

				storage.Count()
			}
		}(i)
	}

	wg.Wait()

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(
		t,
		path,
		workers*iterations,
	)
}

func TestStorageConcurrentFlush(t *testing.T) {
	storage, path := newTestStorage(t)

	const workers = 8
	const documents = 100

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 0; j < documents; j++ {
				text := fmt.Sprintf(
					"Document %d/%d",
					id,
					j,
				)

				saved, err := storage.Save(Document{
					Text: text,
				})

				if err != nil || !saved {
					t.Errorf("save failed: %v", err)
				}
			}
		}(i)
	}

	for i := 0; i < 4; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 50; j++ {
				if err := storage.Flush(); err != nil {
					t.Errorf("flush failed: %v", err)
				}
			}
		}()
	}

	wg.Wait()

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(
		t,
		path,
		workers*documents,
	)
}

func TestStorageIdempotentClose(t *testing.T) {
	storage, _ := newTestStorage(t)

	for i := 0; i < 5; i++ {
		if err := storage.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
	}
}

func TestStorageClosedOperations(t *testing.T) {
	storage, _ := newTestStorage(t)

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	saved, err := storage.Save(Document{
		Text: "Storage has been closed",
	})

	if saved || !errors.Is(err, ErrStorageClosed) {
		t.Fatalf("unexpected save result: %v, %v", saved, err)
	}

	if err := storage.Flush(); !errors.Is(
		err,
		ErrStorageClosed,
	) {
		t.Fatalf("unexpected flush error: %v", err)
	}

	if err := storage.Sync(); !errors.Is(
		err,
		ErrStorageClosed,
	) {
		t.Fatalf("unexpected sync error: %v", err)
	}
}

func TestStorageConcurrentClose(t *testing.T) {
	storage, path := newTestStorage(t)

	var wg sync.WaitGroup
	var successful atomic.Int64

	const workers = 16

	saved, err := storage.Save(Document{
		Text: "Initial document",
	})

	if err != nil || !saved {
		t.Fatal("initial save failed")
	}

	successful.Add(1)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 0; j < 100; j++ {
				saved, err := storage.Save(Document{
					Text: fmt.Sprintf(
						"Document %d/%d",
						id,
						j,
					),
				})

				if errors.Is(err, ErrStorageClosed) {
					return
				}

				if err != nil {
					t.Errorf("unexpected error: %v", err)
					return
				}

				if saved {
					successful.Add(1)
				}
			}
		}(i)
	}

	for i := 0; i < 4; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if err := storage.Close(); err != nil {
				t.Errorf("close failed: %v", err)
			}
		}()
	}

	wg.Wait()

	expected := int(successful.Load())

	if storage.Count() != uint64(expected) {
		t.Fatal("stored document count mismatch")
	}

	validateStoredDocuments(t, path, expected)
}

func TestStorageSync(t *testing.T) {
	storage, path := newTestStorage(t)

	saved, err := storage.Save(Document{
		Text: "Synchronized document",
	})

	if err != nil || !saved {
		t.Fatal("save failed")
	}

	if err := storage.Sync(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, 1)
}

func TestStorageWriteFailure(t *testing.T) {
	storage, _ := newTestStorage(t)

	if err := storage.file.Close(); err != nil {
		t.Fatal(err)
	}

	saved, err := storage.Save(Document{
		Text: "Buffered document",
	})

	if err != nil || !saved {
		t.Fatal("expected initial buffered save")
	}

	if err := storage.Flush(); err == nil {
		t.Fatal("expected flush failure")
	}

	saved, err = storage.Save(Document{
		Text: "Should not be accepted",
	})

	if err == nil || saved {
		t.Fatal("storage accepted document after failure")
	}

	if storage.Count() != 1 {
		t.Fatal("failed save changed document count")
	}

	if err := storage.Close(); err == nil {
		t.Fatal("close should report the storage failure")
	}
}

func TestNormalizeContent(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Hello World", "Hello World"},
		{"Hello    World", "Hello World"},
		{"Hello\nWorld", "Hello World"},
		{"Hello\tWorld", "Hello World"},
		{"  Hello World  ", "Hello World"},
		{"\n\t ", ""},
		{"", ""},
	}

	for _, tt := range tests {
		got := NormalizeContent(tt.input)

		if got != tt.want {
			t.Errorf(
				"NormalizeContent(%q) = %q, want %q",
				tt.input,
				got,
				tt.want,
			)
		}
	}
}

func TestContentHashNormalization(t *testing.T) {
	expected := ContentHash("Hello World")

	variants := []string{
		"Hello   World",
		"Hello\nWorld",
		"Hello\tWorld",
		"  Hello World  ",
	}

	for _, content := range variants {
		if ContentHash(content) != expected {
			t.Errorf(
				"hash mismatch for %q",
				content,
			)
		}
	}
}

func TestContentHashDistinct(t *testing.T) {
	original := ContentHash("Hello World")

	variants := []string{
		"hello world",
		"World Hello",
		"Hello World!",
		"Hello Go",
	}

	for _, content := range variants {
		if ContentHash(content) == original {
			t.Errorf(
				"unexpected matching hash for %q",
				content,
			)
		}
	}
}
