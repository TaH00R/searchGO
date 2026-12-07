package frontier

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSQLiteSeenBatchMixed(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(4, 2)

	inserted, err := frontier.PushBatch(ctx, tasks)

	if err != nil || inserted != len(tasks) {
		t.Fatal("push failed", inserted, err)
	}

	unknown := "https://example.com/unknown"

	urls := []string{
		tasks[0].URL,
		tasks[3].URL,
		tasks[7].URL,
		unknown,
		tasks[0].URL,
	}

	seen, err := frontier.SeenBatch(ctx, urls)

	if err != nil {
		t.Fatal(err)
	}

	if len(seen) != 3 {
		t.Fatalf(
			"expected 3 known URLs, got %d",
			len(seen),
		)
	}

	for _, i := range []int{0, 3, 7} {
		if _, exists := seen[tasks[i].URL]; !exists {
			t.Fatal("known URL missing")
		}
	}

	if _, exists := seen[unknown]; exists {
		t.Fatal("unknown URL incorrectly found")
	}
}

func TestSQLiteSeenBatchChunks(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 2000)

	tasks := claimBatchTestTasks(8, 128)

	inserted, err := frontier.PushBatch(ctx, tasks)

	if err != nil || inserted != len(tasks) {
		t.Fatal("push failed", err)
	}

	urls := make([]string, 0, 2048)

	for i, task := range tasks {
		urls = append(urls, task.URL)

		urls = append(urls, fmt.Sprintf(
			"https://example.com/unknown/%d",
			i,
		))
	}

	seen, err := frontier.SeenBatch(ctx, urls)

	if err != nil {
		t.Fatal(err)
	}

	if len(seen) != 1024 {
		t.Fatalf(
			"expected 1024 known URLs, got %d",
			len(seen),
		)
	}

	for _, task := range tasks {
		if _, exists := seen[task.URL]; !exists {
			t.Fatalf("missing URL: %s", task.URL)
		}
	}

	t.Logf(
		"Checked %d URLs across multiple chunks",
		len(urls),
	)
}

func TestSQLiteSeenBatchTaskStates(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(6, 1)

	if _, err := frontier.PushBatch(ctx, tasks); err != nil {
		t.Fatal(err)
	}

	claimed, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		5,
	)

	if err != nil || len(claimed) != 5 {
		t.Fatal("claim failed", err)
	}

	if err := frontier.Complete(
		ctx,
		claimed[0].URL,
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.Fail(
		ctx,
		claimed[1].URL,
		errors.New("test failure"),
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.Block(
		ctx,
		claimed[2].URL,
		"test block",
	); err != nil {
		t.Fatal(err)
	}

	if err := frontier.ScheduleRetry(
		ctx,
		claimed[3].URL,
		time.Now().Add(time.Hour),
		errors.New("retry"),
	); err != nil {
		t.Fatal(err)
	}

	urls := make([]string, 0, len(tasks))

	for _, task := range tasks {
		urls = append(urls, task.URL)
	}

	seen, err := frontier.SeenBatch(ctx, urls)

	if err != nil {
		t.Fatal(err)
	}

	if len(seen) != 6 {
		t.Fatal("deduplication depends on task state")
	}
}

func TestSQLiteSeenBatchEmpty(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	seen, err := frontier.SeenBatch(
		context.Background(),
		nil,
	)

	if err != nil || len(seen) != 0 {
		t.Fatal("empty lookup failed", err)
	}
}

func TestSQLiteSeenBatchCancelled(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := frontier.SeenBatch(
		ctx,
		[]string{"https://example.com/"},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected cancellation, got %v",
			err,
		)
	}
}

func BenchmarkSQLiteSeenBatch(b *testing.B) {
	ctx := context.Background()

	const taskCount = 1024

	for _, bulk := range []bool{false, true} {
		name := "individual"

		if bulk {
			name = "bulk"
		}

		b.Run(name, func(b *testing.B) {
			frontier, err := NewSQLiteFrontier(
				ctx,
				b.TempDir()+"/frontier.db",
				taskCount,
			)

			if err != nil {
				b.Fatal(err)
			}

			defer frontier.Close()

			tasks := claimBatchTestTasks(64, 16)

			inserted, err := frontier.PushBatch(
				ctx,
				tasks,
			)

			if err != nil || inserted != taskCount {
				b.Fatal("push failed", err)
			}

			urls := make([]string, 0, taskCount*2)

			for i, task := range tasks {
				urls = append(urls, task.URL)

				urls = append(urls, fmt.Sprintf(
					"https://unknown.example.com/%d",
					i,
				))
			}

			b.ReportAllocs()
			b.ResetTimer()

			for n := 0; n < b.N; n++ {
				found := 0

				if bulk {
					seen, err := frontier.SeenBatch(
						ctx,
						urls,
					)

					if err != nil {
						b.Fatal(err)
					}

					found = len(seen)
				} else {
					for _, targetURL := range urls {
						exists, err := frontier.Seen(
							ctx,
							targetURL,
						)

						if err != nil {
							b.Fatal(err)
						}

						if exists {
							found++
						}
					}
				}

				if found != taskCount {
					b.Fatal("incorrect lookup result")
				}
			}

			b.StopTimer()

			total := float64(b.N) * float64(len(urls))

			b.ReportMetric(
				total/b.Elapsed().Seconds(),
				"lookups/sec",
			)

			b.ReportMetric(
				float64(len(urls)),
				"lookups/op",
			)

			b.ReportMetric(
				float64(b.Elapsed().Nanoseconds())/total,
				"ns/lookup",
			)

			queries := len(urls)

			if bulk {
				queries = (len(urls) +
					MaxSeenBatchSize - 1) /
					MaxSeenBatchSize
			}

			b.ReportMetric(
				float64(queries),
				"queries/op",
			)
		})
	}
}
