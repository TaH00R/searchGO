package crawler

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type TaskState string

const (
	TaskPending    TaskState = "pending"
	TaskInProgress TaskState = "in_progress"
	TaskCompleted  TaskState = "completed"
	TaskRetryWait  TaskState = "retry_wait"
	TaskFailed     TaskState = "failed"
	TaskBlocked    TaskState = "blocked"
)

const frontierSchema = `
CREATE TABLE IF NOT EXISTS crawl_tasks (
    id INTEGER PRIMARY KEY,

    url TEXT NOT NULL UNIQUE,
    origin TEXT NOT NULL,

    depth INTEGER NOT NULL
        CHECK(depth >= 0),

    state TEXT NOT NULL DEFAULT 'pending'
        CHECK(state IN (
            'pending',
            'in_progress',
            'completed',
            'retry_wait',
            'failed',
            'blocked'
        )),

    retries INTEGER NOT NULL DEFAULT 0
        CHECK(retries >= 0),

    retry_at INTEGER NOT NULL DEFAULT 0,

    discovered_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,

    last_error TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_tasks_ready
ON crawl_tasks(state, retry_at, id);

CREATE INDEX IF NOT EXISTS idx_tasks_origin
ON crawl_tasks(origin, state, retry_at, id);

CREATE INDEX IF NOT EXISTS idx_tasks_origin_count
ON crawl_tasks(origin);
`

type SQLiteFrontier struct {
	db            *sql.DB
	maxDiscovered int
}

// NewSQLiteFrontier opens or creates a persistent
// frontier database at the supplied path.
func NewSQLiteFrontier(
	ctx context.Context,
	path string,
	maxDiscovered int,
) (*SQLiteFrontier, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf(
			"frontier database path cannot be empty",
		)
	}

	if maxDiscovered <= 0 {
		return nil, fmt.Errorf(
			"invalid frontier discovery limit",
		)
	}

	absolutePath, err := filepath.Abs(path)

	if err != nil {
		return nil, err
	}

	// Ensure the database directory exists.
	if err := os.MkdirAll(
		filepath.Dir(absolutePath),
		0755,
	); err != nil {
		return nil, fmt.Errorf(
			"creating frontier directory: %w",
			err,
		)
	}

	// Construct the connection string.
	databasePath := filepath.ToSlash(absolutePath)

	// SQLite file URIs on Windows require a
	// leading slash before the drive letter.
	if filepath.VolumeName(absolutePath) != "" &&
		!strings.HasPrefix(databasePath, "/") {

		databasePath = "/" + databasePath
	}

	uri := url.URL{
		Scheme: "file",
		Path:   databasePath,
	}

	params := uri.Query()

	params.Add("_pragma", "busy_timeout(5000)")
	params.Add("_pragma", "journal_mode(WAL)")
	params.Add("_pragma", "synchronous(FULL)")

	uri.RawQuery = params.Encode()

	db, err := sql.Open("sqlite", uri.String())

	if err != nil {
		return nil, fmt.Errorf(
			"opening frontier database: %w",
			err,
		)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		db.Close()

		return nil, fmt.Errorf(
			"connecting to frontier database: %w",
			err,
		)
	}

	frontier := &SQLiteFrontier{
		db:            db,
		maxDiscovered: maxDiscovered,
	}

	if err := frontier.initialize(ctx); err != nil {
		db.Close()

		return nil, err
	}

	return frontier, nil
}

// initialize creates the frontier schema and
// validates the database schema version.
func (f *SQLiteFrontier) initialize(
	ctx context.Context,
) error {
	tx, err := f.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	var version int

	if err := tx.QueryRowContext(
		ctx,
		"PRAGMA user_version",
	).Scan(&version); err != nil {

		return err
	}

	switch version {
	case 0:
		// Initialize a new frontier database.
		if _, err := tx.ExecContext(
			ctx,
			frontierSchema,
		); err != nil {

			return fmt.Errorf(
				"creating frontier schema: %w",
				err,
			)
		}

		if _, err := tx.ExecContext(
			ctx,
			"PRAGMA user_version = 1",
		); err != nil {

			return err
		}

	case 1:
		// Current supported schema version.

	default:
		return fmt.Errorf(
			"unsupported frontier schema version: %d",
			version,
		)
	}

	return tx.Commit()
}

// Close releases database connections and
// associated SQLite resources.
func (f *SQLiteFrontier) Close() error {
	return f.db.Close()
}
