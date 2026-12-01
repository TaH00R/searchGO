package crawler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidTaskState indicates that a task does
// not exist or is not in the required lifecycle state.
var ErrInvalidTaskState = errors.New(
	"invalid crawl task state",
)

// Claim atomically reserves the next eligible task.
//
// Excluded origins may include origins with active
// workers or origins currently under cooldown.
func (f *SQLiteFrontier) Claim(
	ctx context.Context,
	now time.Time,
	excludedOrigins []string,
) (CrawlTask, bool, error) {
	if err := ctx.Err(); err != nil {
		return CrawlTask{}, false, err
	}

	tx, err := f.db.BeginTx(ctx, nil)

	if err != nil {
		return CrawlTask{}, false, err
	}

	defer tx.Rollback()

	query := `
        SELECT
            id,
            url,
            origin,
            depth,
            retries,
            retry_at
        FROM crawl_tasks
        WHERE state IN ('pending', 'retry_wait')
          AND retry_at <= ?
    `

	args := []any{now.UnixMilli()}

	// Exclude origins that are temporarily
	// unavailable to the scheduler.
	if len(excludedOrigins) > 0 {
		placeholders := make(
			[]string,
			len(excludedOrigins),
		)

		for i, origin := range excludedOrigins {
			placeholders[i] = "?"
			args = append(args, origin)
		}

		query += " AND origin NOT IN (" +
			strings.Join(placeholders, ",") +
			")"
	}

	query += " ORDER BY id LIMIT 1"

	var id int64
	var retryAt int64
	var task CrawlTask

	err = tx.QueryRowContext(
		ctx,
		query,
		args...,
	).Scan(
		&id,
		&task.URL,
		&task.Origin,
		&task.Depth,
		&task.Retries,
		&retryAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return CrawlTask{}, false, nil
	}

	if err != nil {
		return CrawlTask{}, false, err
	}

	if retryAt != 0 {
		task.RetryAt = time.UnixMilli(retryAt)
	}

	// Reserve the selected task before exposing
	// it to the caller.
	result, err := tx.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = 'in_progress',
            updated_at = ?
        WHERE id = ?
          AND state IN ('pending', 'retry_wait')
        `,
		now.UnixMilli(),
		id,
	)

	if err != nil {
		return CrawlTask{}, false, err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return CrawlTask{}, false, err
	}

	if affected != 1 {
		return CrawlTask{}, false,
			ErrInvalidTaskState
	}

	// A task is only considered claimed after
	// the database transaction commits.
	if err := tx.Commit(); err != nil {
		return CrawlTask{}, false, err
	}

	return task, true, nil
}

// finishTask transitions an in-progress task
// into a terminal lifecycle state.
func (f *SQLiteFrontier) finishTask(
	ctx context.Context,
	targetURL string,
	state TaskState,
	message string,
) error {
	switch state {
	case TaskCompleted, TaskFailed, TaskBlocked:
		// Valid terminal states.

	default:
		return ErrInvalidTaskState
	}

	result, err := f.db.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = ?,
            retry_at = 0,
            last_error = ?,
            updated_at = ?
        WHERE url = ?
          AND state = 'in_progress'
        `,
		string(state),
		message,
		time.Now().UnixMilli(),
		targetURL,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	return nil
}

// Complete marks a successfully processed task
// as completed while retaining its URL history.
func (f *SQLiteFrontier) Complete(
	ctx context.Context,
	targetURL string,
) error {
	return f.finishTask(
		ctx,
		targetURL,
		TaskCompleted,
		"",
	)
}

// Fail records a permanently failed crawl task.
func (f *SQLiteFrontier) Fail(
	ctx context.Context,
	targetURL string,
	cause error,
) error {
	message := ""

	if cause != nil {
		message = cause.Error()
	}

	return f.finishTask(
		ctx,
		targetURL,
		TaskFailed,
		message,
	)
}

// Block records a task rejected by robots.txt
// or another crawl restriction.
func (f *SQLiteFrontier) Block(
	ctx context.Context,
	targetURL string,
	reason string,
) error {
	return f.finishTask(
		ctx,
		targetURL,
		TaskBlocked,
		reason,
	)
}

// ScheduleRetry returns an in-progress task to
// the waiting queue with a persistent retry deadline.
func (f *SQLiteFrontier) ScheduleRetry(
	ctx context.Context,
	targetURL string,
	retryAt time.Time,
	cause error,
) error {
	if retryAt.IsZero() ||
		retryAt.UnixMilli() <= 0 {

		return fmt.Errorf(
			"invalid retry deadline",
		)
	}

	message := ""

	if cause != nil {
		message = cause.Error()
	}

	// Round up to milliseconds so the persisted
	// deadline never becomes earlier than requested.
	deadline := retryAt.UnixMilli()

	if retryAt.Nanosecond()%int(time.Millisecond) != 0 {
		deadline++
	}

	result, err := f.db.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = 'retry_wait',
            retries = retries + 1,
            retry_at = ?,
            last_error = ?,
            updated_at = ?
        WHERE url = ?
          AND state = 'in_progress'
        `,
		deadline,
		message,
		time.Now().UnixMilli(),
		targetURL,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	return nil
}

// NextReadyAt returns the earliest waiting task
// deadline, excluding temporarily unavailable origins.
func (f *SQLiteFrontier) NextReadyAt(
	ctx context.Context,
	excludedOrigins []string,
) (time.Time, bool, error) {
	query := `
        SELECT MIN(retry_at)
        FROM crawl_tasks
        WHERE state IN ('pending', 'retry_wait')
    `

	args := make([]any, 0, len(excludedOrigins))

	if len(excludedOrigins) > 0 {
		placeholders := make(
			[]string,
			len(excludedOrigins),
		)

		for i, origin := range excludedOrigins {
			placeholders[i] = "?"
			args = append(args, origin)
		}

		query += " AND origin NOT IN (" +
			strings.Join(placeholders, ",") +
			")"
	}

	var deadline sql.NullInt64

	if err := f.db.QueryRowContext(
		ctx,
		query,
		args...,
	).Scan(&deadline); err != nil {

		return time.Time{}, false, err
	}

	if !deadline.Valid {
		return time.Time{}, false, nil
	}

	// A zero deadline represents an immediately
	// eligible pending task.
	if deadline.Int64 == 0 {
		return time.Time{}, true, nil
	}

	return time.UnixMilli(
		deadline.Int64,
	), true, nil
}

// Release returns an interrupted task to the
// waiting queue without consuming a retry.
func (f *SQLiteFrontier) Release(
	ctx context.Context,
	targetURL string,
) error {
	result, err := f.db.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = CASE
                WHEN retry_at > 0
                    THEN 'retry_wait'
                ELSE 'pending'
            END,
            updated_at = ?
        WHERE url = ?
          AND state = 'in_progress'
        `,
		time.Now().UnixMilli(),
		targetURL,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	return nil
}

// Recover returns tasks interrupted by a previous
// crawler process to the waiting queue.
//
// Call only during startup, before workers begin.
func (f *SQLiteFrontier) Recover(
	ctx context.Context,
) (int, error) {
	result, err := f.db.ExecContext(
		ctx,
		`
        UPDATE crawl_tasks
        SET state = CASE
                WHEN retry_at > 0
                    THEN 'retry_wait'
                ELSE 'pending'
            END,
            updated_at = ?
        WHERE state = 'in_progress'
        `,
		time.Now().UnixMilli(),
	)

	if err != nil {
		return 0, err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return 0, err
	}

	return int(affected), nil
}
