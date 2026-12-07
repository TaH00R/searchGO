package frontier

import (
	"context"
	"fmt"
	"time"

	"search-engine/internal/urlutil"
)

func validatePersistentTask(task CrawlTask) error {
	normalized, err := urlutil.NormalizeURL(task.URL)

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

	origin, err := urlutil.NormalizedOrigin(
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

func (f *SQLiteFrontier) Capacity() int {
	return f.maxDiscovered
}
