package frontier

import (
	"context"
	"strings"
)

const MaxSeenBatchSize = 256

func (f *SQLiteFrontier) SeenBatch(
	ctx context.Context,
	urls []string,
) (map[string]struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})

	for start := 0; start < len(urls); start += MaxSeenBatchSize {
		end := min(
			start+MaxSeenBatchSize,
			len(urls),
		)

		if err := ctx.Err(); err != nil {
			return nil, err
		}

		chunk := urls[start:end]

		placeholders := make(
			[]string,
			len(chunk),
		)

		args := make(
			[]any,
			len(chunk),
		)

		for i, targetURL := range chunk {
			placeholders[i] = "?"
			args[i] = targetURL
		}

		query := `
			SELECT url
			FROM crawl_tasks
			WHERE url IN (` +
			strings.Join(placeholders, ",") +
			`)`

		rows, err := f.db.QueryContext(
			ctx,
			query,
			args...,
		)

		if err != nil {
			return nil, err
		}

		for rows.Next() {
			var targetURL string

			if err := rows.Scan(&targetURL); err != nil {
				rows.Close()
				return nil, err
			}

			seen[targetURL] = struct{}{}
		}

		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}

		if err := rows.Close(); err != nil {
			return nil, err
		}
	}

	return seen, nil
}
