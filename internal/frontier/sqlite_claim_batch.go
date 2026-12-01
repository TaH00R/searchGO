package frontier

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const MaxClaimBatchSize = 128

func (f *SQLiteFrontier) ClaimBatch(
	ctx context.Context,
	now time.Time,
	excludedOrigins []string,
	limit int,
) ([]CrawlTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if limit < 0 || limit > MaxClaimBatchSize {
		return nil, fmt.Errorf(
			"invalid claim batch size: %d",
			limit,
		)
	}

	if limit == 0 {
		return nil, nil
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	query := `
		SELECT id, url, origin, depth, retries, retry_at
		FROM crawl_tasks
		WHERE id IN (
			SELECT MIN(id)
			FROM crawl_tasks
			WHERE state IN ('pending', 'retry_wait')
			  AND retry_at <= ?
	`

	args := []any{now.UnixMilli()}

	if len(excludedOrigins) > 0 {
		placeholders := make(
			[]string,
			len(excludedOrigins),
		)

		for i, origin := range excludedOrigins {
			placeholders[i] = "?"
			args = append(args, origin)
		}

		query += `
			AND origin NOT IN (` +
			strings.Join(placeholders, ",") +
			`)`
	}

	query += `
			GROUP BY origin
			ORDER BY MIN(id)
			LIMIT ?
		)
		ORDER BY id
	`

	args = append(args, limit)

	rows, err := tx.QueryContext(
		ctx,
		query,
		args...,
	)

	if err != nil {
		return nil, err
	}

	type claimedTask struct {
		id   int64
		task CrawlTask
	}

	selected := make(
		[]claimedTask,
		0,
		limit,
	)

	for rows.Next() {
		var entry claimedTask
		var retryAt int64

		err := rows.Scan(
			&entry.id,
			&entry.task.URL,
			&entry.task.Origin,
			&entry.task.Depth,
			&entry.task.Retries,
			&retryAt,
		)

		if err != nil {
			rows.Close()
			return nil, err
		}

		if retryAt != 0 {
			entry.task.RetryAt = time.UnixMilli(
				retryAt,
			)
		}

		selected = append(selected, entry)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if len(selected) == 0 {
		return nil, nil
	}

	update, err := tx.PrepareContext(
		ctx,
		`UPDATE crawl_tasks
		 SET state = 'in_progress',
		     updated_at = ?
		 WHERE id = ?
		   AND state IN ('pending', 'retry_wait')`,
	)

	if err != nil {
		return nil, err
	}

	defer update.Close()

	tasks := make(
		[]CrawlTask,
		0,
		len(selected),
	)

	for _, entry := range selected {
		result, err := update.ExecContext(
			ctx,
			now.UnixMilli(),
			entry.id,
		)

		if err != nil {
			return nil, err
		}

		affected, err := result.RowsAffected()

		if err != nil {
			return nil, err
		}

		if affected != 1 {
			return nil, fmt.Errorf(
				"%w: %s",
				ErrInvalidTaskState,
				entry.task.URL,
			)
		}

		tasks = append(tasks, entry.task)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return tasks, nil
}
