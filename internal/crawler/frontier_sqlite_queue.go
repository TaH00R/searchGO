package crawler

import (
	"context"
	"fmt"
	"time"
)

func validatePersistentTask(task CrawlTask) error {
	normalized, err := NormalizeURL(task.URL)

	if err != nil {
		return fmt.Errorf(
			"invalid task URL: %w",
			err,
		)
	}

	if normalized != task.URL {
		return fmt.Errorf(
			"task URL must be normalized",
		)
	}

	origin, err := getNormalizedOrigin(
		normalized,
	)

	if err != nil {
		return err
	}

	if task.Origin != origin {
		return fmt.Errorf(
			"task origin does not match URL",
		)
	}

	if task.Depth < 0 {
		return fmt.Errorf(
			"task depth cannot be negative",
		)
	}

	if task.Retries != 0 ||
		!task.RetryAt.IsZero() {

		return fmt.Errorf(
			"new task cannot contain retry state",
		)
	}

	return nil
}

// PushBatch inserts newly discovered tasks in a
// single transaction while enforcing deduplication
// and the global discovery limit.
func (f *SQLiteFrontier) PushBatch(
	ctx context.Context,
	tasks []CrawlTask,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	if len(tasks) == 0 {
		return 0, nil
	}

	// Validate every task before opening a
	// transaction or modifying the database.
	for _, task := range tasks {
		if err := validatePersistentTask(task); err != nil {
			return 0, err
		}
	}

	tx, err := f.db.BeginTx(ctx, nil)

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	// Count all discovered URLs, including
	// completed and permanently failed tasks.
	var discovered int

	if err := tx.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM crawl_tasks",
	).Scan(&discovered); err != nil {

		return 0, err
	}

	remaining := f.maxDiscovered - discovered

	if remaining <= 0 {
		return 0, nil
	}

	stmt, err := tx.PrepareContext(
		ctx,
		`
        INSERT INTO crawl_tasks (
            url,
            origin,
            depth,
            discovered_at,
            updated_at
        )
        VALUES (?, ?, ?, ?, ?)
        ON CONFLICT(url) DO NOTHING
        `,
	)

	if err != nil {
		return 0, err
	}

	defer stmt.Close()

	now := time.Now().UnixMilli()

	inserted := 0

	for _, task := range tasks {
		if inserted >= remaining {
			break
		}

		if err := ctx.Err(); err != nil {
			return 0, err
		}

		result, err := stmt.ExecContext(
			ctx,
			task.URL,
			task.Origin,
			task.Depth,
			now,
			now,
		)

		if err != nil {
			return 0, fmt.Errorf(
				"inserting crawl task: %w",
				err,
			)
		}

		affected, err := result.RowsAffected()

		if err != nil {
			return 0, err
		}
		inserted += int(affected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf(
			"committing crawl tasks: %w",
			err,
		)
	}

	return inserted, nil
}

// Push inserts a single newly discovered task.
func (f *SQLiteFrontier) Push(
	ctx context.Context,
	task CrawlTask,
) (bool, error) {
	inserted, err := f.PushBatch(
		ctx,
		[]CrawlTask{task},
	)

	return inserted == 1, err
}

// Seen reports whether a URL has ever been
// discovered by this persistent frontier.
func (f *SQLiteFrontier) Seen(
	ctx context.Context,
	targetURL string,
) (bool, error) {
	var exists bool

	err := f.db.QueryRowContext(
		ctx,
		`
        SELECT EXISTS (
            SELECT 1
            FROM crawl_tasks
            WHERE url = ?
        )
        `,
		targetURL,
	).Scan(&exists)

	if err != nil {
		return false, err
	}

	return exists, nil
}

// Discovered returns the total number of unique
// URLs ever inserted into the frontier.
func (f *SQLiteFrontier) Discovered(
	ctx context.Context,
) (int, error) {
	var count int

	err := f.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM crawl_tasks",
	).Scan(&count)

	return count, err
}

// Len returns the number of tasks waiting
// to be processed, including delayed retries.
func (f *SQLiteFrontier) Len(
	ctx context.Context,
) (int, error) {
	var count int

	err := f.db.QueryRowContext(
		ctx,
		`
        SELECT COUNT(*)
        FROM crawl_tasks
        WHERE state IN ('pending', 'retry_wait')
        `,
	).Scan(&count)

	return count, err
}

// OriginDiscovered returns the number of
// discovered URLs belonging to an origin.
func (f *SQLiteFrontier) OriginDiscovered(
	ctx context.Context,
	origin string,
) (int, error) {
	var count int

	err := f.db.QueryRowContext(
		ctx,
		`
        SELECT COUNT(*)
        FROM crawl_tasks
        WHERE origin = ?
        `,
		origin,
	).Scan(&count)

	return count, err
}

// Empty reports whether the frontier contains
// any pending or delayed retry tasks.
func (f *SQLiteFrontier) Empty(
	ctx context.Context,
) (bool, error) {
	var exists bool

	err := f.db.QueryRowContext(
		ctx,
		`
        SELECT EXISTS (
            SELECT 1
            FROM crawl_tasks
            WHERE state IN (
                'pending',
                'retry_wait'
            )
        )
        `,
	).Scan(&exists)

	if err != nil {
		return false, err
	}

	return !exists, nil
}

// Capacity returns the maximum number of
// unique URLs permitted in this frontier.
func (f *SQLiteFrontier) Capacity() int {
	return f.maxDiscovered
}
