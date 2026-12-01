package crawler

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// newTestSQLiteFrontier creates an isolated
// persistent frontier for a test.
func newTestSQLiteFrontier(
	t *testing.T,
	capacity int,
) *SQLiteFrontier {
	t.Helper()

	frontier, err := NewSQLiteFrontier(
		context.Background(),
		filepath.Join(t.TempDir(), "crawl.db"),
		capacity,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := frontier.Close(); err != nil {
			t.Error(err)
		}
	})

	return frontier
}

// persistentTestTask constructs a normalized
// crawl task with its corresponding origin.
func persistentTestTask(id int) CrawlTask {
	return CrawlTask{
		URL: fmt.Sprintf(
			"https://example.com/page/%d",
			id,
		),
		Origin: "https://example.com",
		Depth:  0,
	}
}

// Verify insertion and persistent URL deduplication.
func TestSQLiteFrontierPush(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	task := persistentTestTask(1)

	inserted, err := frontier.Push(ctx, task)

	if err != nil {
		t.Fatal(err)
	}

	if !inserted {
		t.Fatal("new task was not inserted")
	}

	inserted, err = frontier.Push(ctx, task)

	if err != nil {
		t.Fatal(err)
	}

	if inserted {
		t.Fatal("duplicate task was inserted")
	}

	seen, err := frontier.Seen(ctx, task.URL)

	if err != nil {
		t.Fatal(err)
	}

	if !seen {
		t.Fatal("inserted URL was not discovered")
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"expected one discovered URL, got %d",
			count,
		)
	}
}

// Verify that batch insertion accepts unique URLs
// while ignoring duplicate entries.
func TestSQLiteFrontierPushBatch(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(1),
		persistentTestTask(3),
		persistentTestTask(2),
	}

	inserted, err := frontier.PushBatch(
		ctx,
		tasks,
	)

	if err != nil {
		t.Fatal(err)
	}

	if inserted != 3 {
		t.Fatalf(
			"expected 3 insertions, got %d",
			inserted,
		)
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != 3 {
		t.Fatal("incorrect discovery count")
	}
}

// Verify that duplicate URLs do not consume
// additional discovery capacity.
func TestSQLiteFrontierCapacity(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 3)

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(3),
		persistentTestTask(4),
	}

	inserted, err := frontier.PushBatch(
		ctx,
		tasks,
	)

	if err != nil {
		t.Fatal(err)
	}

	if inserted != 3 {
		t.Fatalf(
			"incorrect insertion count: %d",
			inserted,
		)
	}

	insertedTask, err := frontier.Push(
		ctx,
		persistentTestTask(5),
	)

	if err != nil {
		t.Fatal(err)
	}

	if insertedTask {
		t.Fatal("frontier capacity exceeded")
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != frontier.Capacity() {
		t.Fatal("incorrect capacity accounting")
	}
}

// Verify pending task counts, discovery counts
// and origin-specific accounting.
func TestSQLiteFrontierQueries(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	empty, err := frontier.Empty(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if !empty {
		t.Fatal("new frontier is not empty")
	}

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		{
			URL:    "https://another.example/a",
			Origin: "https://another.example",
		},
	}

	if _, err := frontier.PushBatch(
		ctx,
		tasks,
	); err != nil {
		t.Fatal(err)
	}

	pending, err := frontier.Len(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if pending != 3 {
		t.Fatal("incorrect pending task count")
	}

	count, err := frontier.OriginDiscovered(
		ctx,
		"https://example.com",
	)

	if err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatal("incorrect origin discovery count")
	}

	// Simulate a completed task. Public state
	// transition methods will be implemented next.
	_, err = frontier.db.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = 'completed'
        WHERE url = ?
        `,
		tasks[0].URL,
	)

	if err != nil {
		t.Fatal(err)
	}

	pending, err = frontier.Len(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if pending != 2 {
		t.Fatal("completed task counted as pending")
	}

	discovered, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if discovered != 3 {
		t.Fatal("completed task lost from history")
	}

	seen, err := frontier.Seen(
		ctx,
		tasks[0].URL,
	)

	if err != nil || !seen {
		t.Fatal("completed URL was not retained")
	}
}

// Verify that an invalid task prevents the
// entire batch from being inserted.
func TestSQLiteFrontierInvalidTask(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := []CrawlTask{
		persistentTestTask(1),
		{
			URL:    "not-a-url",
			Origin: "invalid",
		},
		persistentTestTask(2),
	}

	inserted, err := frontier.PushBatch(
		ctx,
		tasks,
	)

	if err == nil {
		t.Fatal("invalid task accepted")
	}

	if inserted != 0 {
		t.Fatal("invalid batch was partially inserted")
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("invalid batch modified database")
	}
}

// Verify that a database insertion failure rolls
// back previously inserted tasks in the same batch.
func TestSQLiteFrontierBatchRollback(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	// Inject a database failure when attempting
	// to insert the second task.
	_, err := frontier.db.ExecContext(
		ctx,
		`
        CREATE TRIGGER reject_test_task
        BEFORE INSERT ON crawl_tasks
        WHEN NEW.url = 'https://example.com/page/2'
        BEGIN
            SELECT RAISE(ABORT, 'injected failure');
        END;
        `,
	)

	if err != nil {
		t.Fatal(err)
	}

	inserted, err := frontier.PushBatch(
		ctx,
		[]CrawlTask{
			persistentTestTask(1),
			persistentTestTask(2),
			persistentTestTask(3),
		},
	)

	if err == nil {
		t.Fatal("expected database insertion failure")
	}

	if inserted != 0 {
		t.Fatal("failed transaction reported insertions")
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf(
			"transaction rollback failed: %d records",
			count,
		)
	}
}

// Verify that concurrent batch insertions preserve
// every unique task without database corruption.
func TestSQLiteFrontierConcurrentPush(t *testing.T) {
	ctx := context.Background()

	const workers = 32
	const tasksPerWorker = 100
	const total = workers * tasksPerWorker

	frontier := newTestSQLiteFrontier(t, total)

	var wg sync.WaitGroup
	var inserted atomic.Int64

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			tasks := make(
				[]CrawlTask,
				0,
				tasksPerWorker,
			)

			for i := 0; i < tasksPerWorker; i++ {
				taskID := id*tasksPerWorker + i

				tasks = append(
					tasks,
					persistentTestTask(taskID),
				)
			}

			count, err := frontier.PushBatch(
				ctx,
				tasks,
			)

			if err != nil {
				t.Errorf(
					"worker %d: %v",
					id,
					err,
				)

				return
			}

			inserted.Add(int64(count))
		}(worker)
	}

	wg.Wait()

	if inserted.Load() != total {
		t.Fatalf(
			"expected %d insertions, got %d",
			total,
			inserted.Load(),
		)
	}

	discovered, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if discovered != total {
		t.Fatal("concurrent insertion lost tasks")
	}

	t.Logf(
		"Successfully persisted %d tasks from %d workers",
		total,
		workers,
	)
}

// Verify that concurrent insertion attempts
// cannot create duplicate URL records.
func TestSQLiteFrontierConcurrentDeduplication(
	t *testing.T,
) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	const workers = 32

	var wg sync.WaitGroup
	var inserted atomic.Int64

	task := persistentTestTask(1)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			saved, err := frontier.Push(
				ctx,
				task,
			)

			if err != nil {
				t.Error(err)

				return
			}

			if saved {
				inserted.Add(1)
			}
		}()
	}

	wg.Wait()

	if inserted.Load() != 1 {
		t.Fatalf(
			"expected one insertion, got %d",
			inserted.Load(),
		)
	}

	discovered, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if discovered != 1 {
		t.Fatal("duplicate database records detected")
	}
}

// Verify that concurrent insertions cannot
// collectively exceed the discovery limit.
func TestSQLiteFrontierConcurrentCapacity(
	t *testing.T,
) {
	ctx := context.Background()

	const capacity = 50
	const workers = 16
	const batchSize = 10

	frontier := newTestSQLiteFrontier(
		t,
		capacity,
	)

	var wg sync.WaitGroup
	var inserted atomic.Int64

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(worker int) {
			defer wg.Done()

			tasks := make(
				[]CrawlTask,
				0,
				batchSize,
			)

			for j := 0; j < batchSize; j++ {
				tasks = append(
					tasks,
					persistentTestTask(
						worker*batchSize+j,
					),
				)
			}

			count, err := frontier.PushBatch(
				ctx,
				tasks,
			)

			if err != nil {
				t.Error(err)
				return
			}

			inserted.Add(int64(count))
		}(i)
	}

	wg.Wait()

	discovered, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if discovered != capacity ||
		inserted.Load() != capacity {

		t.Fatalf(
			"capacity violation: discovered=%d inserted=%d",
			discovered,
			inserted.Load(),
		)
	}
}

// Verify that URL deduplication survives closing
// and reopening the frontier database.
func TestSQLiteFrontierPersistentDeduplication(
	t *testing.T,
) {
	ctx := context.Background()

	path := filepath.Join(
		t.TempDir(),
		"crawl.db",
	)

	first, err := NewSQLiteFrontier(
		ctx,
		path,
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	task := persistentTestTask(1)

	inserted, err := first.Push(ctx, task)

	if err != nil || !inserted {
		first.Close()
		t.Fatal("initial insertion failed", err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := NewSQLiteFrontier(
		ctx,
		path,
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer second.Close()

	inserted, err = second.Push(ctx, task)

	if err != nil {
		t.Fatal(err)
	}

	if inserted {
		t.Fatal("duplicate accepted after reopening")
	}

	seen, err := second.Seen(ctx, task.URL)

	if err != nil || !seen {
		t.Fatal("URL history lost after reopening")
	}
}

// Verify that an already cancelled context
// cannot modify the persistent frontier.
func TestSQLiteFrontierCancelledPush(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	inserted, err := frontier.Push(
		ctx,
		persistentTestTask(1),
	)

	if err == nil {
		t.Fatal("expected cancellation error")
	}

	if inserted {
		t.Fatal("cancelled operation inserted task")
	}

	count, err := frontier.Discovered(
		context.Background(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("cancelled operation modified database")
	}
}
