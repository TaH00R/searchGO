package frontier

import (
	"context"
	"fmt"
	"time"
)

type TaskAcknowledgement struct {
	URL         string
	DocumentID  uint64
	ContentHash string
}

func validateAcknowledgementBatch(
	acks []TaskAcknowledgement,
) error {
	seen := make(map[string]struct{}, len(acks))

	for _, ack := range acks {
		if ack.URL == "" {
			return fmt.Errorf(
				"acknowledgement URL is empty",
			)
		}

		if _, exists := seen[ack.URL]; exists {
			return fmt.Errorf(
				"duplicate acknowledgement: %s",
				ack.URL,
			)
		}

		seen[ack.URL] = struct{}{}

		if ack.DocumentID == 0 &&
			ack.ContentHash != "" {

			return fmt.Errorf(
				"content hash without document ID: %s",
				ack.URL,
			)
		}

		if ack.DocumentID != 0 &&
			ack.ContentHash == "" {

			return fmt.Errorf(
				"document ID without content hash: %s",
				ack.URL,
			)
		}
	}

	return nil
}

func (f *SQLiteFrontier) CompleteBatch(
	ctx context.Context,
	acks []TaskAcknowledgement,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if len(acks) == 0 {
		return nil
	}

	if err := validateAcknowledgementBatch(acks); err != nil {
		return err
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	update, err := tx.PrepareContext(
		ctx,
		`UPDATE crawl_tasks
		 SET state = 'completed',
		     retry_at = 0,
		     last_error = '',
		     updated_at = ?
		 WHERE url = ?
		   AND state = 'in_progress'`,
	)

	if err != nil {
		return err
	}

	defer update.Close()

	now := time.Now().UnixMilli()

	for _, ack := range acks {
		result, err := update.ExecContext(
			ctx,
			now,
			ack.URL,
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
				ack.URL,
			)
		}

		if ack.DocumentID == 0 {
			continue
		}

		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO stored_documents
			 (url, document_id, content_hash)
			 VALUES (?, ?, ?)`,
			ack.URL,
			ack.DocumentID,
			ack.ContentHash,
		)

		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
