package crawler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// frontierFactory constructs a frontier
// implementation for shared contract testing.
type frontierFactory func(
	*testing.T,
	int,
) TaskFrontier

// TestFrontierContract verifies that all frontier
// implementations satisfy the same core behaviour.
func TestFrontierContract(t *testing.T) {
	factories := []struct {
		name string
		new  frontierFactory
	}{
		{
			name: "Memory",

			new: func(
				t *testing.T,
				capacity int,
			) TaskFrontier {
				t.Helper()

				frontier, err :=
					NewMemoryFrontierAdapter(
						capacity,
					)

				if err != nil {
					t.Fatal(err)
				}

				return frontier
			},
		},
		{
			name: "SQLite",

			new: func(
				t *testing.T,
				capacity int,
			) TaskFrontier {
				t.Helper()

				frontier, err :=
					NewSQLiteFrontier(
						context.Background(),
						filepath.Join(
							t.TempDir(),
							"crawl.db",
						),
						capacity,
					)

				if err != nil {
					t.Fatal(err)
				}

				return frontier
			},
		},
	}

	for _, factory := range factories {
		t.Run(factory.name, func(t *testing.T) {
			runFrontierContract(
				t,
				factory.new,
			)
		})
	}
}

func runFrontierContract(
	t *testing.T,
	newFrontier frontierFactory,
) {
	t.Helper()

	ctx := context.Background()

	frontier := newFrontier(t, 3)

	defer frontier.Close()

	tasks := []CrawlTask{
		persistentTestTask(1),
		persistentTestTask(2),
		persistentTestTask(3),
		persistentTestTask(4),
	}

	// Both implementations must enforce
	// the same discovery capacity.
	inserted, err := frontier.PushBatch(
		ctx,
		tasks,
	)

	if err != nil || inserted != 3 {
		t.Fatalf(
			"incorrect insertion: %d, %v",
			inserted,
			err,
		)
	}

	// Duplicate URLs must be rejected.
	duplicate, err := frontier.Push(
		ctx,
		tasks[0],
	)

	if err != nil || duplicate {
		t.Fatal(
			"duplicate insertion accepted",
			err,
		)
	}

	// Discovery count includes every known URL.
	discovered, err := frontier.Discovered(ctx)

	if err != nil || discovered != 3 {
		t.Fatal(
			"incorrect discovery count",
			err,
		)
	}

	originCount, err := frontier.OriginDiscovered(
		ctx,
		tasks[0].Origin,
	)

	if err != nil || originCount != 3 {
		t.Fatal(
			"incorrect origin count",
			err,
		)
	}

	now := time.Now().Truncate(
		time.Millisecond,
	)

	// Claim the first task.
	first, ok, err := frontier.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil ||
		!ok ||
		first.URL != tasks[0].URL {

		t.Fatal(
			"incorrect first claim",
			err,
		)
	}

	// Complete the claimed task.
	if err := frontier.Complete(
		ctx,
		first.URL,
	); err != nil {
		t.Fatal(err)
	}

	// A completed task must not be completed again.
	err = frontier.Complete(ctx, first.URL)

	if !errors.Is(err, ErrInvalidTaskState) {
		t.Fatal("invalid completion accepted")
	}

	// Completed URLs must remain discovered.
	seen, err := frontier.Seen(
		ctx,
		first.URL,
	)

	if err != nil || !seen {
		t.Fatal(
			"completed URL history lost",
			err,
		)
	}

	// Claim a second task and schedule a retry.
	second, ok, err := frontier.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil ||
		!ok ||
		second.URL != tasks[1].URL {

		t.Fatal("incorrect second claim")
	}

	deadline := now.Add(time.Second)

	if err := frontier.ScheduleRetry(
		ctx,
		second.URL,
		deadline,
		errors.New("temporary failure"),
	); err != nil {
		t.Fatal(err)
	}

	// The delayed task must not prevent another
	// immediately eligible task from being claimed.
	third, ok, err := frontier.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil ||
		!ok ||
		third.URL != tasks[2].URL {

		t.Fatal("delayed retry blocked ready task")
	}

	if err := frontier.Complete(
		ctx,
		third.URL,
	); err != nil {
		t.Fatal(err)
	}

	// Only the delayed retry remains.
	_, ok, err = frontier.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil || ok {
		t.Fatal("retry claimed too early")
	}

	readyAt, exists, err :=
		frontier.NextReadyAt(ctx, nil)

	if err != nil ||
		!exists ||
		!readyAt.Equal(deadline) {

		t.Fatal("incorrect retry deadline")
	}

	// Excluded origins must not produce tasks
	// even after the retry deadline.
	_, ok, err = frontier.Claim(
		ctx,
		deadline,
		[]string{second.Origin},
	)

	if err != nil || ok {
		t.Fatal("origin exclusion ignored")
	}

	// Claim the retry once it becomes eligible.
	retried, ok, err := frontier.Claim(
		ctx,
		deadline,
		nil,
	)

	if err != nil ||
		!ok ||
		retried.URL != second.URL ||
		retried.Retries != 1 {

		t.Fatal("incorrect retry state")
	}

	// Release the task without consuming a retry.
	if err := frontier.Release(
		ctx,
		retried.URL,
	); err != nil {
		t.Fatal(err)
	}

	retried, ok, err = frontier.Claim(
		ctx,
		deadline,
		nil,
	)

	if err != nil ||
		!ok ||
		retried.Retries != 1 {

		t.Fatal("release modified retry state")
	}

	// Recover an outstanding claim.
	recovered, err := frontier.Recover(ctx)

	if err != nil || recovered != 1 {
		t.Fatal(
			"incorrect recovery count",
			recovered,
			err,
		)
	}

	retried, ok, err = frontier.Claim(
		ctx,
		deadline,
		nil,
	)

	if err != nil || !ok {
		t.Fatal("recovered task unavailable")
	}

	if err := frontier.Complete(
		ctx,
		retried.URL,
	); err != nil {
		t.Fatal(err)
	}

	// All tasks have reached terminal states.
	empty, err := frontier.Empty(ctx)

	if err != nil || !empty {
		t.Fatal("frontier should be empty")
	}

	// Historical discovery count must remain.
	discovered, err = frontier.Discovered(ctx)

	if err != nil || discovered != 3 {
		t.Fatal("discovery history lost")
	}
}
