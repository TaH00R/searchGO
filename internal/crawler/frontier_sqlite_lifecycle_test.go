package crawler

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// claimTestTask claims an eligible task and
// fails the test if none can be retrieved.
func claimTestTask(
	t *testing.T,
	frontier *SQLiteFrontier,
	now time.Time,
) CrawlTask {
	t.Helper()

	task, ok, err := frontier.Claim(
		context.Background(),
		now,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !ok {
		t.Fatal("expected an eligible task")
	}

	return task
}

// Verify that tasks are claimed in discovery
// order and removed from the waiting queue.
func TestSQLiteFrontierClaim(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(3),
	}

	if _, err := frontier.PushBatch(
		ctx,
		tasks,
	); err != nil {
		t.Fatal(err)
	}

	for _, expected := range tasks {
		task := claimTestTask(
			t,
			frontier,
			time.Now(),
		)

		if task.URL != expected.URL {
			t.Fatalf(
				"got %s, want %s",
				task.URL,
				expected.URL,
			)
		}
	}

	_, ok, err := frontier.Claim(
		ctx,
		time.Now(),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("already claimed task returned")
	}

	pending, err := frontier.Len(ctx)

	if err != nil || pending != 0 {
		t.Fatal("incorrect waiting task count", err)
	}

	discovered, err := frontier.Discovered(ctx)

	if err != nil || discovered != 3 {
		t.Fatal("claimed tasks lost from history", err)
	}
}

// Verify that the scheduler can exclude
// origins that are temporarily unavailable.
func TestSQLiteFrontierClaimExcludedOrigin(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	first := persistentTestTask(1)

	second := CrawlTask{
		URL:    "https://another.example/a",
		Origin: "https://another.example",
	}

	if _, err := frontier.PushBatch(
		ctx,
		[]CrawlTask{first, second},
	); err != nil {
		t.Fatal(err)
	}

	task, ok, err := frontier.Claim(
		ctx,
		time.Now(),
		[]string{first.Origin},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !ok || task.URL != second.URL {
		t.Fatal("excluded origin was not respected")
	}

	remaining := claimTestTask(
		t,
		frontier,
		time.Now(),
	)

	if remaining.URL != first.URL {
		t.Fatal("excluded task was lost")
	}
}

// Verify completion, permanent failure and
// policy rejection transitions.
func TestSQLiteFrontierTerminalStates(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(3),
	}

	if _, err := frontier.PushBatch(
		ctx,
		tasks,
	); err != nil {
		t.Fatal(err)
	}

	for range tasks {
		claimTestTask(t, frontier, time.Now())
	}

	if err := frontier.Complete(
		ctx,
		tasks[0].URL,
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.Fail(
		ctx,
		tasks[1].URL,
		errors.New("HTTP 404"),
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.Block(
		ctx,
		tasks[2].URL,
		"robots restriction",
	); err != nil {
		t.Fatal(err)
	}

	expected := []struct {
		state   TaskState
		message string
	}{
		{TaskCompleted, ""},
		{TaskFailed, "HTTP 404"},
		{TaskBlocked, "robots restriction"},
	}

	for i, task := range tasks {
		var state string
		var message string

		err := frontier.db.QueryRowContext(
			ctx,
			`
            SELECT state, last_error
            FROM crawl_tasks
            WHERE url = ?
            `,
			task.URL,
		).Scan(&state, &message)

		if err != nil {
			t.Fatal(err)
		}

		if state != string(expected[i].state) ||
			message != expected[i].message {

			t.Fatalf(
				"incorrect terminal state: %s %s",
				state,
				message,
			)
		}
	}

	empty, err := frontier.Empty(ctx)

	if err != nil || !empty {
		t.Fatal("terminal tasks remained pending", err)
	}
}

// Verify that unclaimed or already completed
// tasks cannot be transitioned incorrectly.
func TestSQLiteFrontierInvalidTransition(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	task := persistentTestTask(1)

	if _, err := frontier.Push(
		ctx,
		task,
	); err != nil {
		t.Fatal(err)
	}

	err := frontier.Complete(ctx, task.URL)

	if !errors.Is(err, ErrInvalidTaskState) {
		t.Fatal("unclaimed task was completed")
	}

	claimTestTask(t, frontier, time.Now())

	if err := frontier.Complete(
		ctx,
		task.URL,
	); err != nil {
		t.Fatal(err)
	}

	err = frontier.Complete(ctx, task.URL)

	if !errors.Is(err, ErrInvalidTaskState) {
		t.Fatal("completed task transitioned again")
	}

	err = frontier.Release(ctx, task.URL)

	if !errors.Is(err, ErrInvalidTaskState) {
		t.Fatal("completed task was released")
	}
}

// Verify that delayed retries cannot be claimed
// before their persisted deadline.
func TestSQLiteFrontierRetryScheduling(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	task := persistentTestTask(1)

	if _, err := frontier.Push(
		ctx,
		task,
	); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Millisecond)

	claimTestTask(t, frontier, now)

	deadline := now.Add(10 * time.Second)

	if err := frontier.ScheduleRetry(
		ctx,
		task.URL,
		deadline,
		errors.New("HTTP 503"),
	); err != nil {
		t.Fatal(err)
	}

	_, ok, err := frontier.Claim(
		ctx,
		deadline.Add(-time.Millisecond),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("retry claimed before deadline")
	}

	readyAt, exists, err := frontier.NextReadyAt(
		ctx,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !exists || !readyAt.Equal(deadline) {
		t.Fatalf(
			"incorrect retry deadline: %s",
			readyAt,
		)
	}

	retried := claimTestTask(
		t,
		frontier,
		deadline,
	)

	if retried.URL != task.URL ||
		retried.Retries != 1 ||
		!retried.RetryAt.Equal(deadline) {

		t.Fatalf(
			"retry state was not preserved: %+v",
			retried,
		)
	}
}

// Verify that releasing an interrupted task
// does not consume an additional retry.
func TestSQLiteFrontierRelease(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	task := persistentTestTask(1)

	if _, err := frontier.Push(
		ctx,
		task,
	); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Millisecond)

	claimTestTask(t, frontier, now)

	if err := frontier.Release(
		ctx,
		task.URL,
	); err != nil {
		t.Fatal(err)
	}

	released := claimTestTask(
		t,
		frontier,
		now,
	)

	if released.URL != task.URL ||
		released.Retries != 0 {

		t.Fatal("release modified task identity")
	}

	deadline := now.Add(time.Second)

	if err := frontier.ScheduleRetry(
		ctx,
		task.URL,
		deadline,
		errors.New("temporary failure"),
	); err != nil {
		t.Fatal(err)
	}

	claimTestTask(t, frontier, deadline)

	if err := frontier.Release(
		ctx,
		task.URL,
	); err != nil {
		t.Fatal(err)
	}

	retried := claimTestTask(
		t,
		frontier,
		deadline,
	)

	if retried.Retries != 1 ||
		!retried.RetryAt.Equal(deadline) {

		t.Fatal("release lost existing retry state")
	}
}

// Verify that interrupted tasks survive reopening
// and can be recovered without losing retry state.
func TestSQLiteFrontierRecovery(t *testing.T) {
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

	defer first.Close()

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(3),
	}

	if _, err := first.PushBatch(
		ctx,
		tasks,
	); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Millisecond)

	// Task 1 completes successfully.
	claimTestTask(t, first, now)

	if err := first.Complete(
		ctx,
		tasks[0].URL,
	); err != nil {
		t.Fatal(err)
	}

	// Task 2 is interrupted during processing.
	claimTestTask(t, first, now)

	// Task 3 is interrupted during a retry.
	claimTestTask(t, first, now)

	deadline := now.Add(10 * time.Second)

	if err := first.ScheduleRetry(
		ctx,
		tasks[2].URL,
		deadline,
		errors.New("temporary failure"),
	); err != nil {
		t.Fatal(err)
	}

	claimTestTask(t, first, deadline)

	// Close without completing either claimed task.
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

	recovered, err := second.Recover(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if recovered != 2 {
		t.Fatalf(
			"expected 2 recovered tasks, got %d",
			recovered,
		)
	}

	task := claimTestTask(
		t,
		second,
		now,
	)

	if task.URL != tasks[1].URL ||
		task.Retries != 0 {

		t.Fatal("incorrect recovered pending task")
	}

	// The recovered retry must still respect
	// its original persisted deadline.
	_, ok, err := second.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("recovered retry became eligible early")
	}

	task = claimTestTask(
		t,
		second,
		deadline,
	)

	if task.URL != tasks[2].URL ||
		task.Retries != 1 ||
		!task.RetryAt.Equal(deadline) {

		t.Fatalf(
			"incorrect recovered retry: %+v",
			task,
		)
	}

	discovered, err := second.Discovered(ctx)

	if err != nil || discovered != 3 {
		t.Fatal("persistent URL history was lost", err)
	}
}

// Verify that concurrent consumers cannot
// claim the same task more than once.
func TestSQLiteFrontierConcurrentClaim(t *testing.T) {
	ctx := context.Background()

	const total = 1000
	const workers = 32

	frontier := newTestSQLiteFrontier(
		t,
		total,
	)

	tasks := make([]CrawlTask, 0, total)

	for i := 0; i < total; i++ {
		tasks = append(
			tasks,
			persistentTestTask(i),
		)
	}

	inserted, err := frontier.PushBatch(
		ctx,
		tasks,
	)

	if err != nil {
		t.Fatal(err)
	}

	if inserted != total {
		t.Fatal("incorrect initial insertion count")
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	claimed := make(map[string]int)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for {
				task, ok, err := frontier.Claim(
					ctx,
					time.Now(),
					nil,
				)

				if err != nil {
					t.Error(err)

					return
				}

				if !ok {
					return
				}

				mu.Lock()

				claimed[task.URL]++

				mu.Unlock()

				if err := frontier.Complete(
					ctx,
					task.URL,
				); err != nil {

					t.Error(err)

					return
				}
			}
		}()
	}

	wg.Wait()

	if len(claimed) != total {
		t.Fatalf(
			"expected %d unique claims, got %d",
			total,
			len(claimed),
		)
	}

	for targetURL, count := range claimed {
		if count != 1 {
			t.Errorf(
				"%s claimed %d times",
				targetURL,
				count,
			)
		}
	}

	var completed int

	err = frontier.db.QueryRowContext(
		ctx,
		`
        SELECT COUNT(*)
        FROM crawl_tasks
        WHERE state = 'completed'
        `,
	).Scan(&completed)

	if err != nil {
		t.Fatal(err)
	}

	if completed != total {
		t.Fatalf(
			"expected %d completions, got %d",
			total,
			completed,
		)
	}

	t.Logf(
		"%d tasks successfully claimed and completed by %d workers",
		total,
		workers,
	)
}

// Verify that a cancelled claim does not reserve
// or remove an eligible task.
func TestSQLiteFrontierCancelledClaim(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	task := persistentTestTask(1)

	if _, err := frontier.Push(
		context.Background(),
		task,
	); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, ok, err := frontier.Claim(
		ctx,
		time.Now(),
		nil,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatal("expected context cancellation")
	}

	if ok {
		t.Fatal("cancelled operation claimed a task")
	}

	recovered := claimTestTask(
		t,
		frontier,
		time.Now(),
	)

	if recovered.URL != task.URL {
		t.Fatal("cancelled claim lost task")
	}
}
