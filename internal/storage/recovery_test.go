package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func recoveryTestDocument(id uint64) Document {
	text := fmt.Sprintf(
		"Unique document content %d",
		id,
	)

	return Document{
		ID: id,
		URL: fmt.Sprintf(
			"https://example.com/page/%d",
			id,
		),
		Text:        text,
		ContentHash: ContentHash(text),
	}
}

func encodeRecoveryDocuments(
	t *testing.T,
	docs ...Document,
) []byte {
	t.Helper()

	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)

	for _, doc := range docs {
		if err := encoder.Encode(doc); err != nil {
			t.Fatal(err)
		}
	}

	return buffer.Bytes()
}

func TestStorageRecoveryEmpty(t *testing.T) {
	state, err := scanDocumentRecords(
		strings.NewReader(""),
	)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 0 ||
		state.NextID != 1 ||
		state.ValidBytes != 0 ||
		state.TrailingBytes != 0 {

		t.Fatalf(
			"incorrect empty recovery state: %+v",
			state,
		)
	}
}

func TestStorageRecoveryValidDocuments(t *testing.T) {
	docs := []Document{
		recoveryTestDocument(1),
		recoveryTestDocument(2),
		recoveryTestDocument(3),
	}

	data := encodeRecoveryDocuments(
		t,
		docs...,
	)

	state, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 3 {
		t.Fatal("incorrect document count")
	}

	if state.NextID != 4 {
		t.Fatal("incorrect next document ID")
	}

	if state.ValidBytes != int64(len(data)) {
		t.Fatal("incorrect valid byte offset")
	}

	if state.TrailingBytes != 0 {
		t.Fatal("unexpected trailing bytes")
	}

	for _, doc := range docs {
		if _, exists := state.Hashes[doc.ContentHash]; !exists {
			t.Fatal("content hash was not recovered")
		}

		if _, exists := state.URLs[doc.URL]; !exists {
			t.Fatal("document URL was not recovered")
		}
	}
}

func TestStorageRecoveryTrailingRecord(t *testing.T) {
	valid := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(2),
	)

	partial := []byte(
		`{"id":3,"url":"https://example.com/`,
	)

	data := append(
		append([]byte(nil), valid...),
		partial...,
	)

	state, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 2 ||
		state.NextID != 3 {

		t.Fatal("valid documents were not recovered")
	}

	if state.ValidBytes != int64(len(valid)) {
		t.Fatal("incorrect recovery boundary")
	}

	if state.TrailingBytes != int64(len(partial)) {
		t.Fatal("incorrect trailing byte count")
	}
}

func TestStorageRecoveryCorruptRecord(t *testing.T) {
	first := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	last := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(3),
	)

	data := append(
		append([]byte(nil), first...),
		[]byte("corrupted record\n")...,
	)

	data = append(data, last...)

	state, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err == nil {
		t.Fatal("corrupted record was accepted")
	}

	if state.Documents != 1 {
		t.Fatal("incorrect valid document prefix")
	}

	if state.ValidBytes != int64(len(first)) {
		t.Fatal("incorrect corruption boundary")
	}
}

func TestStorageRecoveryInvalidID(t *testing.T) {
	data := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(3),
	)

	_, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err == nil {
		t.Fatal("missing document ID was accepted")
	}
}

func TestStorageRecoveryInvalidHash(t *testing.T) {
	doc := recoveryTestDocument(1)

	doc.Text = "Modified document content"

	data := encodeRecoveryDocuments(t, doc)

	_, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err == nil {
		t.Fatal("invalid content hash was accepted")
	}
}
func TestStorageRecoveryDuplicateHash(t *testing.T) {
	first := recoveryTestDocument(1)
	second := recoveryTestDocument(2)

	second.Text = first.Text
	second.ContentHash = first.ContentHash

	data := encodeRecoveryDocuments(
		t,
		first,
		second,
	)

	_, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err == nil {
		t.Fatal("duplicate content was accepted")
	}
}

func TestStorageRecoveryLargeRecord(t *testing.T) {
	doc := recoveryTestDocument(1)

	doc.Text = strings.Repeat(
		"Large document content. ",
		50000,
	)

	doc.ContentHash = ContentHash(doc.Text)

	data := encodeRecoveryDocuments(t, doc)

	state, err := scanDocumentRecords(
		bytes.NewReader(data),
	)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 1 {
		t.Fatal("large document was not recovered")
	}

	if state.ValidBytes != int64(len(data)) {
		t.Fatal("incorrect large record byte count")
	}
}

func TestStorageRecoveryExistingStorage(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	storage, err := NewStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	for id := uint64(1); id <= 100; id++ {
		saved, err := storage.Save(
			recoveryTestDocument(id),
		)

		if err != nil || !saved {
			t.Fatal("document save failed", err)
		}
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	state, err := InspectDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 100 ||
		state.NextID != 101 ||
		len(state.Hashes) != 100 ||
		len(state.URLs) != 100 {

		t.Fatal("incorrect recovered storage state")
	}

	after, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("inspection modified the document file")
	}

	t.Logf(
		"Recovered %d documents, %d hashes, next ID=%d",
		state.Documents,
		len(state.Hashes),
		state.NextID,
	)
}

func TestStorageRecoveryRepairTrailing(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	valid := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(2),
	)

	partial := []byte(`{"id":3,"text":"unfinished`)

	data := append(
		append([]byte(nil), valid...),
		partial...,
	)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	result, err := RepairDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Repaired {
		t.Fatal("incomplete record was not repaired")
	}

	if result.RemovedBytes != int64(len(partial)) {
		t.Fatal("incorrect removed byte count")
	}

	if result.Recovery.Documents != 2 ||
		result.Recovery.NextID != 3 ||
		result.Recovery.TrailingBytes != 0 {

		t.Fatalf(
			"incorrect recovery state: %+v",
			result.Recovery,
		)
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, valid) {
		t.Fatal("valid document bytes were modified")
	}

	t.Logf(
		"Removed %d trailing bytes, preserved %d documents",
		result.RemovedBytes,
		result.Recovery.Documents,
	)
}

func TestStorageRecoveryRepairIdempotent(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	valid := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	data := append(
		append([]byte(nil), valid...),
		[]byte(`{"id":2`)...,
	)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	first, err := RepairDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if !first.Repaired {
		t.Fatal("first repair did not occur")
	}

	second, err := RepairDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if second.Repaired ||
		second.RemovedBytes != 0 {

		t.Fatal("second repair modified a valid file")
	}

	if second.Recovery.Documents != 1 ||
		second.Recovery.NextID != 2 ||
		second.Recovery.TrailingBytes != 0 {

		t.Fatal("repeated recovery changed storage state")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, valid) {
		t.Fatal("repeated repair modified valid data")
	}
}

func TestStorageRecoveryRepairRejectCorruption(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	first := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	last := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(3),
	)

	data := append(
		append([]byte(nil), first...),
		[]byte("corrupted document\n")...,
	)

	data = append(data, last...)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	result, err := RepairDocumentStorage(path)

	if err == nil {
		t.Fatal("corrupted complete record was accepted")
	}

	if result.Repaired {
		t.Fatal("corrupted file was automatically modified")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, data) {
		t.Fatal("corrupted file was destructively modified")
	}
}

func TestStorageRecoveryRepairPartialFirstRecord(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	partial := []byte(`{"id":1,"text":"unfinished`)

	if err := os.WriteFile(path, partial, 0644); err != nil {
		t.Fatal(err)
	}

	result, err := RepairDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Repaired ||
		result.RemovedBytes != int64(len(partial)) {

		t.Fatal("incomplete first record was not removed")
	}

	if result.Recovery.Documents != 0 ||
		result.Recovery.NextID != 1 {

		t.Fatal("incorrect empty storage recovery")
	}

	info, err := os.Stat(path)

	if err != nil {
		t.Fatal(err)
	}

	if info.Size() != 0 {
		t.Fatal("expected empty repaired file")
	}
}

func TestStorageRecoveryRepairMissingNewline(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	first := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	second := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(2),
	)

	second = second[:len(second)-1]

	data := append(
		append([]byte(nil), first...),
		second...,
	)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	result, err := RepairDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Repaired ||
		result.Recovery.Documents != 1 ||
		result.Recovery.NextID != 2 {

		t.Fatal("unterminated record was not removed")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, first) {
		t.Fatal("incorrect repaired document contents")
	}
}

func TestStorageRecoveryRepairMissingFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"missing.jsonl",
	)

	_, err := RepairDocumentStorage(path)

	if !os.IsNotExist(err) {
		t.Fatalf(
			"expected missing file error, got %v",
			err,
		)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("recovery unexpectedly created a file")
	}
}

func TestStorageRecoveryOpenExisting(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	original := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(2),
		recoveryTestDocument(3),
	)

	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	if storage.Count() != 3 {
		t.Fatalf(
			"expected 3 documents, got %d",
			storage.Count(),
		)
	}

	for id := uint64(1); id <= 3; id++ {
		doc := recoveryTestDocument(id)

		if !storage.HasContent(doc.ContentHash) {
			t.Fatalf(
				"missing recovered hash for document %d",
				id,
			)
		}
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(original, actual) {
		t.Fatal("opening storage modified valid documents")
	}
}

func TestStorageRecoveryAppend(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	original := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(2),
	)

	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	doc := recoveryTestDocument(3)

	doc.ID = 0

	saved, err := storage.Save(doc)

	if err != nil || !saved {
		t.Fatal("append failed", err)
	}

	if storage.Count() != 3 {
		t.Fatal("incorrect document count after append")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	state, err := InspectDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 3 ||
		state.NextID != 4 ||
		len(state.Hashes) != 3 {

		t.Fatal("incorrect appended storage state")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(actual, original) {
		t.Fatal("existing documents were overwritten")
	}
}

func TestStorageRecoveryPersistentDeduplication(
	t *testing.T,
) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	doc := recoveryTestDocument(1)

	original := encodeRecoveryDocuments(t, doc)

	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	duplicate := Document{
		URL:  "https://example.com/duplicate",
		Text: doc.Text,
	}

	saved, err := storage.Save(duplicate)

	if err != nil {
		t.Fatal(err)
	}

	if saved {
		t.Fatal("duplicate content accepted after recovery")
	}

	if storage.Count() != 1 {
		t.Fatal("duplicate changed document count")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, original) {
		t.Fatal("duplicate modified document storage")
	}
}

func TestStorageRecoveryRepairAndAppend(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	valid := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
		recoveryTestDocument(2),
	)

	partial := []byte(`{"id":3,"text":"unfinished`)

	data := append(
		append([]byte(nil), valid...),
		partial...,
	)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	if storage.Count() != 2 {
		t.Fatal("incorrect recovered document count")
	}

	doc := recoveryTestDocument(3)
	doc.ID = 0

	saved, err := storage.Save(doc)

	if err != nil || !saved {
		t.Fatal("save after repair failed", err)
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	state, err := InspectDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != 3 ||
		state.NextID != 4 ||
		state.TrailingBytes != 0 {

		t.Fatal("incorrect repaired and appended state")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(actual, valid) {
		t.Fatal("repair damaged existing documents")
	}

	t.Logf(
		"Repaired interrupted write and restored %d documents",
		state.Documents,
	)
}

func TestStorageRecoveryMultipleSessions(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	initial, err := NewStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if err := initial.Close(); err != nil {
		t.Fatal(err)
	}

	const sessions = 10
	const docsPerSession = 100

	for session := 0; session < sessions; session++ {
		func() {
			storage, err := OpenRecoveredStorage(path)

			if err != nil {
				t.Fatal(err)
			}

			defer storage.Close()

			expected := uint64(session * docsPerSession)

			if storage.Count() != expected {
				t.Fatalf(
					"session %d: expected %d documents, got %d",
					session,
					expected,
					storage.Count(),
				)
			}

			for i := 0; i < docsPerSession; i++ {
				id := uint64(
					session*docsPerSession + i + 1,
				)

				doc := recoveryTestDocument(id)
				doc.ID = 0

				saved, err := storage.Save(doc)

				if err != nil || !saved {
					t.Fatal("save failed", err)
				}
			}

			if err := storage.Sync(); err != nil {
				t.Fatal(err)
			}

			if err := storage.Close(); err != nil {
				t.Fatal(err)
			}
		}()
	}

	state, err := InspectDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	const total = sessions * docsPerSession

	if state.Documents != total ||
		state.NextID != total+1 ||
		len(state.Hashes) != total ||
		len(state.URLs) != total {

		t.Fatal("incorrect final recovered state")
	}

	t.Logf(
		"Recovered %d documents across %d sessions, next ID=%d",
		state.Documents,
		sessions,
		state.NextID,
	)
}

func TestStorageRecoveryOpenRejectCorruption(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	valid := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	data := append(
		append([]byte(nil), valid...),
		[]byte("corrupted record\n")...,
	)

	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err == nil {
		storage.Close()
		t.Fatal("corrupted storage was accepted")
	}

	actual, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, data) {
		t.Fatal("corrupted storage was modified")
	}
}

func TestStorageRecoveryOpenMissingFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"missing.jsonl",
	)

	storage, err := OpenRecoveredStorage(path)

	if err == nil {
		storage.Close()
		t.Fatal("missing storage file was accepted")
	}

	if !os.IsNotExist(err) &&
		!errors.Is(err, os.ErrNotExist) {

		t.Fatalf(
			"expected missing file error, got %v",
			err,
		)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("recovery created a missing file")
	}
}

func TestStorageRecoveryConcurrentAppend(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	original := encodeRecoveryDocuments(
		t,
		recoveryTestDocument(1),
	)

	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}

	storage, err := OpenRecoveredStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	const workers = 32
	const docsPerWorker = 100

	var wg sync.WaitGroup

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(worker int) {
			defer wg.Done()

			for i := 0; i < docsPerWorker; i++ {
				id := uint64(
					worker*docsPerWorker + i + 2,
				)

				doc := recoveryTestDocument(id)
				doc.ID = 0

				saved, err := storage.Save(doc)

				if err != nil || !saved {
					t.Errorf(
						"worker %d: save failed: %v",
						worker,
						err,
					)

					return
				}
			}
		}(worker)
	}

	wg.Wait()

	const expected = workers*docsPerWorker + 1

	if storage.Count() != expected {
		t.Fatalf(
			"expected %d documents, got %d",
			expected,
			storage.Count(),
		)
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	state, err := InspectDocumentStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	if state.Documents != expected ||
		state.NextID != expected+1 ||
		len(state.Hashes) != expected {

		t.Fatal("incorrect concurrent recovery state")
	}

	t.Logf(
		"Recovered storage accepted %d concurrent inserts",
		workers*docsPerWorker,
	)
}
