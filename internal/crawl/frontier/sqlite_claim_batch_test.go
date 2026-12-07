package frontier

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func claimBatchTestTasks(
	origins int,
	perOrigin int,
) []CrawlTask {
	tasks := make(
		[]CrawlTask,
		0,
		origins*perOrigin,
	)

	for i := 0; i < origins; i++ {
		origin := fmt.Sprintf(
			"https://host%d.example.com",
			i,
		)

		for j := 0; j < perOrigin; j++ {
			tasks = append(tasks, CrawlTask{
				URL: fmt.Sprintf(
					"%s/page/%d",
					origin,
					j,
				),
				Origin: origin,
			})
		}
	}

	return tasks
}

func TestSQLiteClaimBatchDistinctOrigins(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(16, 3)

	inserted, err := frontier.PushBatch(ctx, tasks)

	if err != nil || inserted != len(tasks) {
		t.Fatal("push failed", err)
	}

	claimed, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		16,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(claimed) != 16 {
		t.Fatalf(
			"expected 16 tasks, got %d",
			len(claimed),
		)
	}

	seen := make(map[string]bool)

	for i, task := range claimed {
		if seen[task.Origin] {
			t.Fatal("multiple tasks from same origin")
		}

		seen[task.Origin] = true

		if task.URL != tasks[i*3].URL {
			t.Fatal("FIFO ordering violated")
		}
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskInProgress,
	) != 16 {
		t.Fatal("incorrect claimed state count")
	}

	t.Log("Claimed 16 tasks from 16 distinct origins")
}

func TestSQLiteClaimBatchExcludedOrigins(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(4, 2)

	if _, err := frontier.PushBatch(ctx, tasks); err != nil {
		t.Fatal(err)
	}

	excluded := []string{
		tasks[0].Origin,
		tasks[2].Origin,
	}

	claimed, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		excluded,
		4,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(claimed) != 2 {
		t.Fatalf(
			"expected two eligible origins, got %d",
			len(claimed),
		)
	}

	for _, task := range claimed {
		for _, origin := range excluded {
			if task.Origin == origin {
				t.Fatal("excluded origin was claimed")
			}
		}
	}
}

func TestSQLiteClaimBatchRetryDeadline(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(2, 1)

	if _, err := frontier.PushBatch(ctx, tasks); err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	first, ok, err := frontier.Claim(
		ctx,
		now,
		nil,
	)

	if err != nil || !ok {
		t.Fatal("initial claim failed", err)
	}

	retryAt := now.Add(time.Hour)

	if err := frontier.ScheduleRetry(
		ctx,
		first.URL,
		retryAt,
		fmt.Errorf("temporary failure"),
	); err != nil {
		t.Fatal(err)
	}

	claimed, err := frontier.ClaimBatch(
		ctx,
		now,
		nil,
		16,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(claimed) != 1 ||
		claimed[0].URL == first.URL {

		t.Fatal("future retry was claimed")
	}

	claimed, err = frontier.ClaimBatch(
		ctx,
		retryAt.Add(time.Second),
		nil,
		16,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(claimed) != 1 ||
		claimed[0].URL != first.URL {

		t.Fatal("eligible retry was not claimed")
	}

	if claimed[0].Retries != 1 {
		t.Fatal("retry counter was lost")
	}
}

func TestSQLiteClaimBatchCapacityAndRecovery(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	tasks := claimBatchTestTasks(16, 2)

	if _, err := frontier.PushBatch(ctx, tasks); err != nil {
		t.Fatal(err)
	}

	claimed, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		8,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(claimed) != 8 {
		t.Fatal("claim limit not respected")
	}

	recovered, err := frontier.Recover(ctx)

	if err != nil || recovered != 8 {
		t.Fatal("batch recovery failed", recovered, err)
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskInProgress,
	) != 0 {
		t.Fatal("recovery left in-progress tasks")
	}

	if acknowledgementStateCount(
		t,
		frontier,
		TaskPending,
	) != 32 {
		t.Fatal("recovery lost pending tasks")
	}

	again, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		8,
	)

	if err != nil || len(again) != 8 {
		t.Fatal("reclaim failed", err)
	}

	for i := range claimed {
		if claimed[i].URL != again[i].URL {
			t.Fatal("recovery changed FIFO ordering")
		}
	}
}
func TestSQLiteClaimBatchCancelled(t *testing.T) {
	frontier := newTestSQLiteFrontier(t, 100)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	tasks, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		16,
	)

	if err == nil || len(tasks) != 0 {
		t.Fatal("cancelled claim accepted")
	}
}

func TestSQLiteClaimBatchInvalidLimit(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 100)

	for _, limit := range []int{
		-1,
		MaxClaimBatchSize + 1,
	} {
		_, err := frontier.ClaimBatch(
			ctx,
			time.Now(),
			nil,
			limit,
		)

		if err == nil {
			t.Fatalf(
				"invalid limit accepted: %d",
				limit,
			)
		}
	}

	tasks, err := frontier.ClaimBatch(
		ctx,
		time.Now(),
		nil,
		0,
	)

	if err != nil || len(tasks) != 0 {
		t.Fatal("zero-size batch failed")
	}
}

func BenchmarkSQLiteClaimBatch(b *testing.B) {
	const taskCount = 1024

	for _, batchSize := range []int{
		1, 8, 16, 32, 64,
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

					tasks := claimBatchTestTasks(
						64,
						16,
					)

					inserted, err := frontier.PushBatch(
						ctx,
						tasks,
					)

					if err != nil ||
						inserted != taskCount {

						frontier.Close()
						b.Fatal("push failed", err)
					}

					b.StartTimer()

					claimedCount := 0

					for claimedCount < taskCount {
						claimed, err := frontier.ClaimBatch(
							ctx,
							time.Now(),
							nil,
							batchSize,
						)

						if err != nil {
							b.StopTimer()
							frontier.Close()
							b.Fatal(err)
						}

						if len(claimed) == 0 {
							b.StopTimer()
							frontier.Close()
							b.Fatal("claim stalled")
						}

						claimedCount += len(claimed)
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

				b.ReportMetric(
					taskCount,
					"tasks/op",
				)
			},
		)
	}
}
