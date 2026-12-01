package frontier

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	corpus "search-engine/internal/storage"
)

func TestResumeReconcileInterruptedAcknowledgement(
	t *testing.T,
) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"test-config",
	); err != nil {
		t.Fatal(err)
	}

	doc := recoveryTestDocument(1)

	inserted, err := frontier.Push(
		ctx,
		CrawlTask{
			URL:    doc.URL,
			Origin: "https://example.com",
		},
	)

	if err != nil || !inserted {
		t.Fatal("push failed", err)
	}

	_, claimed, err := frontier.Claim(
		ctx,
		time.Now(),
		nil,
	)

	if err != nil || !claimed {
		t.Fatal("claim failed", err)
	}

	storage, err := corpus.NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	saved, err := storage.Save(doc)
	if err != nil || !saved {
		t.Fatal("save failed", err)
	}

	if err := storage.Sync(); err != nil {
		t.Fatal(err)
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	recovery, err := corpus.InspectDocumentStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	count, err := frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil || count != 1 {
		t.Fatal("reconciliation failed", count, err)
	}

	var state string

	err = frontier.db.QueryRowContext(
		ctx,
		`SELECT state FROM crawl_tasks
		 WHERE url = ?`,
		doc.URL,
	).Scan(&state)

	if err != nil || state != string(TaskCompleted) {
		t.Fatal("document task not completed", err)
	}

	count, err = frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil || count != 0 {
		t.Fatal("reconciliation is not idempotent")
	}
}

func TestResumeRejectMissingDocument(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"test-config",
	); err != nil {
		t.Fatal(err)
	}

	doc := recoveryTestDocument(1)

	inserted, err := frontier.Push(
		ctx,
		CrawlTask{
			URL:    doc.URL,
			Origin: "https://example.com",
		},
	)

	if err != nil || !inserted {
		t.Fatal("push failed", err)
	}

	_, claimed, err := frontier.Claim(
		ctx,
		time.Now(),
		nil,
	)

	if err != nil || !claimed {
		t.Fatal("claim failed", err)
	}

	if err := frontier.CompleteStored(
		ctx,
		doc.URL,
		1,
		doc.ContentHash,
	); err != nil {
		t.Fatal(err)
	}

	recovery := corpus.StorageRecovery{
		NextID: 1,
		Records: make(
			map[string]corpus.RecoveredDocument,
		),
	}

	_, err = frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err == nil {
		t.Fatal("missing acknowledged document accepted")
	}
}
func TestResumeValidateCorpus(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"original-config",
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.ValidateCorpus(
		ctx,
		path,
		"original-config",
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.ValidateCorpus(
		ctx,
		path,
		"changed-config",
	); err == nil {
		t.Fatal("changed configuration accepted")
	}

	if err := frontier.ValidateCorpus(
		ctx,
		path+".other",
		"original-config",
	); err == nil {
		t.Fatal("incorrect output accepted")
	}
}

func recoveryTestDocument(id uint64) corpus.Document {
	text := fmt.Sprintf(
		"Unique document content %d",
		id,
	)

	return corpus.Document{
		ID: id,
		URL: fmt.Sprintf(
			"https://example.com/page/%d",
			id,
		),
		Text:        text,
		ContentHash: corpus.ContentHash(text),
	}
}
