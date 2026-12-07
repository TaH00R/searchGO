package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	corpus "search-engine/internal/corpus"
	frontierdb "search-engine/internal/crawl/frontier"
)

func TestGroupCommitBuffer(t *testing.T) {
	var group groupCommitBuffer

	if group.Ready(time.Now()) {
		t.Fatal("empty group is ready")
	}

	group.Add(CrawlResult{
		Status: StatusSuccess,
	})

	deadline := group.deadline

	if group.Len() != 1 {
		t.Fatal("incorrect group size")
	}

	if group.Ready(deadline.Add(-time.Nanosecond)) {
		t.Fatal("group became ready before deadline")
	}

	if !group.Ready(deadline) {
		t.Fatal("expired group is not ready")
	}

	for group.Len() < groupCommitSize {
		group.Add(CrawlResult{
			Status: StatusSuccess,
		})
	}

	if !group.deadline.Equal(deadline) {
		t.Fatal("adding results extended deadline")
	}

	if !group.Ready(deadline.Add(-time.Millisecond)) {
		t.Fatal("full group is not ready")
	}

	group.Reset()

	if group.Len() != 0 ||
		!group.deadline.IsZero() {

		t.Fatal("group reset failed")
	}
}

func TestGroupCommitMixedResults(t *testing.T) {
	ctx := context.Background()

	frontier, db := newSQLiteCrawlerFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"group-test",
	); err != nil {
		t.Fatal(err)
	}

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		4,
	)

	storage, err := corpus.NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	engine := &Crawler{
		config: Config{
			MaxPages:      10,
			ManagedCorpus: true,
		},
		frontier:        frontier,
		storage:         storage,
		durableFrontier: true,
	}

	stats := NewAtomicCrawlStats()

	results := make([]CrawlResult, 4)

	texts := []string{
		"First unique document",
		"Second unique document",
		"First unique document",
		"",
	}

	for i, ack := range acks {
		results[i] = CrawlResult{
			Task: frontierdb.CrawlTask{
				URL:    ack.URL,
				Origin: "https://example.com",
			},
			Status:     StatusSuccess,
			Downloaded: true,
		}

		stats.IncAttempted()

		if i == 3 {
			results[i].Status = StatusEmpty
			continue
		}

		results[i].Document = &corpus.Document{
			URL:         ack.URL,
			Text:        texts[i],
			ContentHash: corpus.ContentHash(texts[i]),
		}
	}

	if err := engine.commitResultGroup(
		ctx,
		results,
		stats,
	); err != nil {
		t.Fatal(err)
	}

	snapshot := stats.Snapshot()

	if snapshot.Stored != 2 ||
		snapshot.Duplicates != 1 ||
		snapshot.EmptyPages != 1 {

		t.Fatalf(
			"incorrect group statistics: %+v",
			snapshot,
		)
	}

	if storage.Count() != 2 {
		t.Fatal("incorrect storage count")
	}

	if countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	) != 4 {
		t.Fatal("group tasks were not completed")
	}

	recovery, err := corpus.InspectDocumentStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	if recovery.Documents != 2 {
		t.Fatal("documents were not synchronized")
	}

	reconciled, err := frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil || reconciled != 0 {
		t.Fatal(
			"group commit inconsistent",
			reconciled,
			err,
		)
	}

	t.Logf(
		"Committed 4 tasks: 2 stored, 1 duplicate, 1 empty",
	)
}

func TestGroupCommitInterruptedAcknowledgement(t *testing.T) {
	ctx := context.Background()

	frontier, db := newSQLiteCrawlerFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"interrupted-group",
	); err != nil {
		t.Fatal(err)
	}

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		2,
	)

	storage, err := corpus.NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	engine := &Crawler{
		config: Config{
			MaxPages:      10,
			ManagedCorpus: true,
		},
		frontier:        frontier,
		storage:         storage,
		durableFrontier: true,
	}

	stats := NewAtomicCrawlStats()

	results := make([]CrawlResult, 0, 2)

	for i, ack := range acks {
		doc := recoveryTestDocument(uint64(i + 1))
		doc.URL = ack.URL

		results = append(results, CrawlResult{
			Task: frontierdb.CrawlTask{
				URL:    ack.URL,
				Origin: "https://example.com",
			},
			Status:     StatusSuccess,
			Document:   &doc,
			Downloaded: true,
		})
	}

	_, err = db.ExecContext(
		ctx,
		`CREATE TRIGGER reject_document_ack
		 BEFORE INSERT ON stored_documents
		 BEGIN
		     SELECT RAISE(ABORT, 'injected failure');
		 END`,
	)

	if err != nil {
		t.Fatal(err)
	}

	err = engine.commitResultGroup(
		ctx,
		results,
		stats,
	)

	if err == nil {
		t.Fatal("injected failure was ignored")
	}

	if stats.Stored() != 0 {
		t.Fatal("unacknowledged documents counted as committed")
	}

	if countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	) != 0 {
		t.Fatal("partial acknowledgement committed")
	}

	if countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskInProgress,
	) != 2 {
		t.Fatal("task states were not preserved")
	}

	recovery, err := corpus.InspectDocumentStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	if recovery.Documents != 2 {
		t.Fatal("document group was not preserved")
	}

	_, err = db.ExecContext(
		ctx,
		`DROP TRIGGER reject_document_ack`,
	)

	if err != nil {
		t.Fatal(err)
	}

	reconciled, err := frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil || reconciled != 2 {
		t.Fatal(
			"interrupted group recovery failed",
			reconciled,
			err,
		)
	}

	if countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	) != 2 {
		t.Fatal("recovered tasks were not completed")
	}

	t.Logf(
		"Recovered %d interrupted document acknowledgements",
		reconciled,
	)
}

func prepareAcknowledgementTasks(
	t *testing.T,
	frontier *frontierdb.SQLiteFrontier,
	count int,
) []frontierdb.TaskAcknowledgement {
	t.Helper()

	ctx := context.Background()

	tasks := make([]frontierdb.CrawlTask, 0, count)

	for i := 0; i < count; i++ {
		tasks = append(tasks, frontierdb.CrawlTask{
			URL: fmt.Sprintf(
				"https://example.com/page/%d",
				i,
			),
			Origin: "https://example.com",
		})
	}

	inserted, err := frontier.PushBatch(ctx, tasks)

	if err != nil || inserted != count {
		t.Fatal("push failed", inserted, err)
	}

	acks := make([]frontierdb.TaskAcknowledgement, 0, count)

	for i := 0; i < count; i++ {
		task, claimed, err := frontier.Claim(
			ctx,
			time.Now(),
			nil,
		)

		if err != nil || !claimed {
			t.Fatal("claim failed", err)
		}

		acks = append(
			acks,
			frontierdb.TaskAcknowledgement{
				URL: task.URL,
			},
		)
	}

	return acks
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
