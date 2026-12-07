package frontier

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

const readyOriginIndex = `
CREATE INDEX IF NOT EXISTS idx_crawl_ready_origin
ON crawl_tasks(origin, id, retry_at)
WHERE state IN ('pending', 'retry_wait')
`

func TestSQLiteSchedulerQueryPlan(t *testing.T) {
	ctx := context.Background()

	frontier := newTestSQLiteFrontier(t, 1000)

	tasks := claimBatchTestTasks(32, 16)

	if _, err := frontier.PushBatch(
		ctx,
		tasks,
	); err != nil {
		t.Fatal(err)
	}

	printPlan := func(name string) {
		t.Helper()

		rows, err := frontier.db.QueryContext(
			ctx,
			`EXPLAIN QUERY PLAN
			 SELECT id, url, origin, depth,
			        retries, retry_at
			 FROM crawl_tasks
			 WHERE id IN (
			     SELECT MIN(id)
			     FROM crawl_tasks
			     WHERE state IN (
			         'pending', 'retry_wait'
			     )
			       AND retry_at <= ?
			     GROUP BY origin
			     ORDER BY MIN(id)
			     LIMIT ?
			 )
			 ORDER BY id`,
			time.Now().UnixMilli(),
			16,
		)

		if err != nil {
			t.Fatal(err)
		}

		defer rows.Close()

		t.Log(name)

		for rows.Next() {
			var id, parent, unused int
			var detail string

			if err := rows.Scan(
				&id,
				&parent,
				&unused,
				&detail,
			); err != nil {
				t.Fatal(err)
			}

			t.Log(detail)
		}

		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}

	printPlan("BEFORE INDEX")

	if _, err := frontier.db.ExecContext(
		ctx,
		readyOriginIndex,
	); err != nil {
		t.Fatal(err)
	}

	printPlan("AFTER INDEX")
}

func BenchmarkSQLiteFrontierScale(b *testing.B) {
	const (
		origins     = 100
		batchSize   = 16
		claimRounds = 32
	)

	for _, taskCount := range []int{
		1000,
		10000,
		50000,
	} {
		for _, indexed := range []bool{
			false,
			true,
		} {
			mode := "baseline"

			if indexed {
				mode = "indexed"
			}

			name := fmt.Sprintf(
				"tasks_%d/%s",
				taskCount,
				mode,
			)

			b.Run(name, func(b *testing.B) {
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

					if indexed {
						_, err = frontier.db.ExecContext(
							ctx,
							readyOriginIndex,
						)

						if err != nil {
							frontier.Close()
							b.Fatal(err)
						}
					}

					tasks := claimBatchTestTasks(
						origins,
						taskCount/origins,
					)

					inserted, err := frontier.PushBatch(
						ctx,
						tasks,
					)

					if err != nil ||
						inserted != taskCount {

						frontier.Close()
						b.Fatal(
							"push failed",
							inserted,
							err,
						)
					}

					b.StartTimer()

					for round := 0; round < claimRounds; round++ {
						claimed, err := frontier.ClaimBatch(
							ctx,
							time.Now(),
							nil,
							batchSize,
						)

						if err != nil ||
							len(claimed) != batchSize {

							b.StopTimer()
							frontier.Close()

							b.Fatal(
								"claim failed",
								len(claimed),
								err,
							)
						}

						acks := make(
							[]TaskAcknowledgement,
							0,
							len(claimed),
						)

						for _, task := range claimed {
							acks = append(
								acks,
								TaskAcknowledgement{
									URL: task.URL,
								},
							)
						}

						if err := frontier.CompleteBatch(
							ctx,
							acks,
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

				total := float64(
					b.N * claimRounds * batchSize,
				)

				b.ReportMetric(
					total/b.Elapsed().Seconds(),
					"tasks/sec",
				)

				b.ReportMetric(
					float64(
						b.Elapsed().Nanoseconds(),
					)/total,
					"ns/task",
				)

				b.ReportMetric(
					float64(taskCount),
					"frontier-tasks",
				)

				b.ReportMetric(
					float64(claimRounds*batchSize),
					"tasks/op",
				)
			})
		}
	}
}
