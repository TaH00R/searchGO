package frontier

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	storage "search-engine/internal/corpus"
)

const resumeSchema = `
CREATE TABLE IF NOT EXISTS crawl_metadata (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    output_path TEXT NOT NULL,
    config_hash TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS stored_documents (
    url TEXT PRIMARY KEY,
    document_id INTEGER NOT NULL UNIQUE,
    content_hash TEXT NOT NULL
);
`

func (f *SQLiteFrontier) BindCorpus(
	ctx context.Context,
	outputPath string,
	configHash string,
) error {
	absolute, err := filepath.Abs(outputPath)
	if err != nil {
		return err
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	var count int

	err = tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM crawl_tasks`,
	).Scan(&count)

	if err != nil {
		return err
	}

	if count != 0 {
		return fmt.Errorf(
			"cannot bind a nonempty frontier",
		)
	}

	if _, err := tx.ExecContext(
		ctx,
		resumeSchema,
	); err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO crawl_metadata
		 (id, output_path, config_hash)
		 VALUES (1, ?, ?)`,
		absolute,
		configHash,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (f *SQLiteFrontier) ValidateCorpus(
	ctx context.Context,
	outputPath string,
	configHash string,
) error {
	absolute, err := filepath.Abs(outputPath)
	if err != nil {
		return err
	}

	var storedPath string
	var storedHash string

	err = f.db.QueryRowContext(
		ctx,
		`SELECT output_path, config_hash
		 FROM crawl_metadata
		 WHERE id = 1`,
	).Scan(
		&storedPath,
		&storedHash,
	)

	if err != nil {
		return fmt.Errorf(
			"missing or invalid crawl metadata: %w",
			err,
		)
	}

	if storedPath != absolute {
		return fmt.Errorf(
			"document output does not match frontier",
		)
	}

	if storedHash != configHash {
		return fmt.Errorf(
			"crawl configuration differs from original crawl",
		)
	}

	return nil
}

func (f *SQLiteFrontier) CompleteStored(
	ctx context.Context,
	targetURL string,
	documentID uint64,
	contentHash string,
) error {
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	result, err := tx.ExecContext(
		ctx,
		`UPDATE crawl_tasks
		 SET state = 'completed',
		     retry_at = 0,
		     last_error = '',
		     updated_at = ?
		 WHERE url = ?
		   AND state = 'in_progress'`,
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
		return ErrInvalidTaskState
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO stored_documents
		 (url, document_id, content_hash)
		 VALUES (?, ?, ?)`,
		targetURL,
		documentID,
		contentHash,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (f *SQLiteFrontier) ReconcileDocuments(
	ctx context.Context,
	recovery storage.StorageRecovery,
) (int, error) {
	if uint64(len(recovery.Records)) != recovery.Documents {
		return 0, fmt.Errorf(
			"duplicate document URLs in persistent storage",
		)
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	rows, err := tx.QueryContext(
		ctx,
		`SELECT url, document_id, content_hash
		 FROM stored_documents`,
	)

	if err != nil {
		return 0, err
	}

	acknowledged := make(map[string]struct{})

	for rows.Next() {
		var targetURL string
		var documentID uint64
		var contentHash string

		if err := rows.Scan(
			&targetURL,
			&documentID,
			&contentHash,
		); err != nil {
			rows.Close()
			return 0, err
		}

		record, exists := recovery.Records[targetURL]

		if !exists ||
			record.ID != documentID ||
			record.ContentHash != contentHash {

			rows.Close()

			return 0, fmt.Errorf(
				"missing or inconsistent acknowledged document: %s",
				targetURL,
			)
		}

		acknowledged[targetURL] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}

	if err := rows.Close(); err != nil {
		return 0, err
	}

	reconciled := 0

	for targetURL, record := range recovery.Records {
		var state TaskState

		err := tx.QueryRowContext(
			ctx,
			`SELECT state FROM crawl_tasks
			 WHERE url = ?`,
			targetURL,
		).Scan(&state)

		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf(
				"stored document has no frontier task: %s",
				targetURL,
			)
		}

		if err != nil {
			return 0, err
		}

		if _, exists := acknowledged[targetURL]; exists {
			if state != TaskCompleted {
				return 0, fmt.Errorf(
					"acknowledged document has invalid task state: %s",
					targetURL,
				)
			}

			continue
		}

		switch state {
		case TaskInProgress, TaskPending, TaskRetryWait:

		default:
			return 0, fmt.Errorf(
				"unexpected state %s for unacknowledged document %s",
				state,
				targetURL,
			)
		}

		_, err = tx.ExecContext(
			ctx,
			`UPDATE crawl_tasks
			 SET state = 'completed',
			     retry_at = 0,
			     last_error = '',
			     updated_at = ?
			 WHERE url = ?`,
			time.Now().UnixMilli(),
			targetURL,
		)

		if err != nil {
			return 0, err
		}

		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO stored_documents
			 (url, document_id, content_hash)
			 VALUES (?, ?, ?)`,
			targetURL,
			record.ID,
			record.ContentHash,
		)

		if err != nil {
			return 0, err
		}

		reconciled++
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return reconciled, nil
}
