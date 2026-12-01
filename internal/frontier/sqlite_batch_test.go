package frontier

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	corpus "search-engine/internal/storage"
)

func prepareAcknowledgementTasks(
	t *testing.T,
	frontier *SQLiteFrontier,
	count int,
) []TaskAcknowledgement {
	t.Helper()

	ctx := context.Background()

	tasks := make([]CrawlTask, 0, count)

	for i := 0; i < count; i++ {
		tasks = append(tasks, CrawlTask{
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

	acks := make([]TaskAcknowledgement, 0, count)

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
			TaskAcknowledgement{
				URL: task.URL,
			},
		)
	}

	return acks
}

func acknowledgementStateCount(
	t *testing.T,
	frontier *SQLiteFrontier,
	state TaskState,
) int {
	t.Helper()

	var count int

	err := frontier.db.QueryRow(
		`SELECT COUNT(*) FROM crawl_tasks
		 WHERE state = ?`,
		state,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	return count
}

func TestSQLiteCompleteBatchSuccess(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		32,
	)

	if err := frontier.CompleteBatch(ctx, acks); err != nil {
		t.Fatal(err)
	}

	completed := acknowledgementStateCount(
		t,
		frontier,
		TaskCompleted,
	)

	if completed != 32 {
		t.Fatalf(
			"expected 32 completed tasks, got %d",
			completed,
		)
	}
}

func TestSQLiteCompleteBatchRollback(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		16,
	)

	acks[8].URL = "https://example.com/missing"

	err := frontier.CompleteBatch(ctx, acks)

	if !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf(
			"expected invalid task state, got %v",
			err,
		)
	}

	completed := acknowledgementStateCount(
		t,
		frontier,
		TaskCompleted,
	)

	if completed != 0 {
		t.Fatal("partial transaction was committed")
	}

	inProgress := acknowledgementStateCount(
		t,
		frontier,
		TaskInProgress,
	)

	if inProgress != 16 {
		t.Fatal("rollback did not restore task states")
	}
}

func TestSQLiteCompleteBatchManagedCorpus(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

	if err := frontier.BindCorpus(
		ctx,
		path,
		"batch-test-config",
	); err != nil {
		t.Fatal(err)
	}

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		32,
	)

	storage, err := corpus.NewStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	for i := 0; i < 16; i++ {
		doc := corpus.Document{
			URL:  acks[i].URL,
			Text: fmt.Sprintf("Document %d", i),
		}

		doc.ContentHash = corpus.ContentHash(doc.Text)

		saved, err := storage.Save(doc)
		if err != nil || !saved {
			t.Fatal("save failed", err)
		}

		acks[i].DocumentID = storage.Count()
		acks[i].ContentHash = doc.ContentHash
	}

	if err := storage.Sync(); err != nil {
		t.Fatal(err)
	}

	if err := frontier.CompleteBatch(ctx, acks); err != nil {
		t.Fatal(err)
	}

	completed := acknowledgementStateCount(
		t,
		frontier,
		TaskCompleted,
	)

	if completed != 32 {
		t.Fatal("incorrect completed task count")
	}

	var stored int

	err = frontier.db.QueryRow(
		`SELECT COUNT(*) FROM stored_documents`,
	).Scan(&stored)

	if err != nil {
		t.Fatal(err)
	}

	if stored != 16 {
		t.Fatal("incorrect document acknowledgement count")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	recovery, err := corpus.InspectDocumentStorage(path)
	if err != nil {
		t.Fatal(err)
	}

	reconciled, err := frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil || reconciled != 0 {
		t.Fatal(
			"batch acknowledgements inconsistent",
			reconciled,
			err,
		)
	}

	t.Logf(
		"Completed %d tasks, acknowledged %d documents",
		completed,
		stored,
	)
}

func TestSQLiteCompleteBatchDocumentRollback(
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
		"rollback-test-config",
	); err != nil {
		t.Fatal(err)
	}

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		2,
	)

	acks[0].DocumentID = 1
	acks[0].ContentHash = corpus.ContentHash("first")

	acks[1].DocumentID = 1
	acks[1].ContentHash = corpus.ContentHash("second")

	if err := frontier.CompleteBatch(ctx, acks); err == nil {
		t.Fatal("duplicate document ID accepted")
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskCompleted,
	) != 0 {
		t.Fatal("task updates were not rolled back")
	}

	var stored int

	err := frontier.db.QueryRow(
		`SELECT COUNT(*) FROM stored_documents`,
	).Scan(&stored)

	if err != nil {
		t.Fatal(err)
	}

	if stored != 0 {
		t.Fatal("document acknowledgements were not rolled back")
	}
}

func TestSQLiteCompleteBatchInvalidInput(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		1,
	)

	tests := []struct {
		name string
		acks []TaskAcknowledgement
	}{
		{
			name: "empty URL",
			acks: []TaskAcknowledgement{
				{},
			},
		},
		{
			name: "duplicate URL",
			acks: []TaskAcknowledgement{
				acks[0],
				acks[0],
			},
		},
		{
			name: "missing hash",
			acks: []TaskAcknowledgement{
				{
					URL:        acks[0].URL,
					DocumentID: 1,
				},
			},
		},
		{
			name: "missing document ID",
			acks: []TaskAcknowledgement{
				{
					URL:         acks[0].URL,
					ContentHash: corpus.ContentHash("test"),
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := frontier.CompleteBatch(
				ctx,
				tc.acks,
			); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskCompleted,
	) != 0 {
		t.Fatal("invalid input modified frontier")
	}
}

func TestSQLiteCompleteBatchCancelled(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	acks := prepareAcknowledgementTasks(
		t,
		frontier,
		8,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	err := frontier.CompleteBatch(ctx, acks)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskInProgress,
	) != 8 {
		t.Fatal("cancelled batch modified frontier")
	}
}

func BenchmarkSQLiteCompleteBatch(b *testing.B) {
	const taskCount = 1024

	for _, batchSize := range []int{
		1, 8, 16, 32, 64, 128,
	} {
		b.Run(
			fmt.Sprintf("batch_%d", batchSize),
			func(b *testing.B) {
				ctx := context.Background()

				b.ReportAllocs()

				for n := 0; n < b.N; n++ {
					b.StopTimer()

					path := filepath.Join(
						b.TempDir(),
						"frontier.db",
					)

					frontier, err := NewSQLiteFrontier(
						ctx,
						path,
						taskCount,
					)

					if err != nil {
						b.Fatal(err)
					}

					tasks := make(
						[]CrawlTask,
						0,
						taskCount,
					)

					for i := 0; i < taskCount; i++ {
						tasks = append(tasks, CrawlTask{
							URL: fmt.Sprintf(
								"https://example.com/page/%d",
								i,
							),
							Origin: "https://example.com",
						})
					}

					inserted, err := frontier.PushBatch(
						ctx,
						tasks,
					)

					if err != nil || inserted != taskCount {
						frontier.Close()
						b.Fatal("push failed", err)
					}

					acks := make(
						[]TaskAcknowledgement,
						0,
						taskCount,
					)

					for i := 0; i < taskCount; i++ {
						task, claimed, err := frontier.Claim(
							ctx,
							time.Now(),
							nil,
						)

						if err != nil || !claimed {
							frontier.Close()
							b.Fatal("claim failed", err)
						}

						acks = append(
							acks,
							TaskAcknowledgement{
								URL: task.URL,
							},
						)
					}

					b.StartTimer()

					for start := 0; start < len(acks); start += batchSize {
						end := start + batchSize

						if end > len(acks) {
							end = len(acks)
						}

						if err := frontier.CompleteBatch(
							ctx,
							acks[start:end],
						); err != nil {
							b.StopTimer()
							frontier.Close()
							b.Fatal(err)
						}
					}

					b.StopTimer()

					if err := frontier.Close(); err != nil {
						b.Fatal(err)
					}
				}

				total := float64(b.N) * taskCount

				b.ReportMetric(
					total/b.Elapsed().Seconds(),
					"tasks/sec",
				)

				b.ReportMetric(
					float64(b.Elapsed().Nanoseconds())/total,
					"ns/task",
				)

				b.ReportMetric(taskCount, "tasks/op")

				b.ReportMetric(
					float64((taskCount+batchSize-1)/batchSize),
					"transactions/op",
				)
			},
		)
	}
}
