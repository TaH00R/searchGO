package crawler

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Verify that the persistent frontier creates
// its database and required schema.
func TestSQLiteFrontierCreation(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"frontier",
		"crawl.db",
	)

	frontier, err := NewSQLiteFrontier(
		context.Background(),
		path,
		1000,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer frontier.Close()

	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}

	var version int

	err = frontier.db.QueryRow(
		"PRAGMA user_version",
	).Scan(&version)

	if err != nil {
		t.Fatal(err)
	}

	if version != 1 {
		t.Fatalf(
			"incorrect schema version: %d",
			version,
		)
	}

	var count int

	err = frontier.db.QueryRow(
		"SELECT COUNT(*) FROM crawl_tasks",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("new frontier is not empty")
	}
}

// Verify that reopening an existing database
// preserves its stored crawl tasks.
func TestSQLiteFrontierReopen(t *testing.T) {
	ctx := context.Background()

	path := filepath.Join(
		t.TempDir(),
		"crawl.db",
	)

	first, err := NewSQLiteFrontier(
		ctx,
		path,
		1000,
	)

	if err != nil {
		t.Fatal(err)
	}

	// Insert a task directly for this initialization
	// test. The public Push method comes next.
	_, err = first.db.ExecContext(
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
        `,
		"https://example.com/",
		"https://example.com",
		0,
		1000,
		1000,
	)

	if err != nil {
		first.Close()
		t.Fatal(err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := NewSQLiteFrontier(
		ctx,
		path,
		1000,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer second.Close()

	var count int

	err = second.db.QueryRow(
		"SELECT COUNT(*) FROM crawl_tasks",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"persistent task was lost: count=%d",
			count,
		)
	}
}

// Verify that the database uses the expected
// journaling and durability configuration.
func TestSQLiteFrontierConfiguration(t *testing.T) {
	frontier, err := NewSQLiteFrontier(
		context.Background(),
		filepath.Join(t.TempDir(), "crawl.db"),
		1000,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer frontier.Close()

	var journalMode string

	err = frontier.db.QueryRow(
		"PRAGMA journal_mode",
	).Scan(&journalMode)

	if err != nil {
		t.Fatal(err)
	}

	if journalMode != "wal" {
		t.Fatalf(
			"expected WAL mode, got %s",
			journalMode,
		)
	}

	var synchronous int

	err = frontier.db.QueryRow(
		"PRAGMA synchronous",
	).Scan(&synchronous)

	if err != nil {
		t.Fatal(err)
	}

	// SQLite represents FULL as 2.
	if synchronous != 2 {
		t.Fatalf(
			"expected FULL synchronization, got %d",
			synchronous,
		)
	}

	var timeout int

	err = frontier.db.QueryRow(
		"PRAGMA busy_timeout",
	).Scan(&timeout)

	if err != nil {
		t.Fatal(err)
	}

	if timeout != 5000 {
		t.Fatalf(
			"incorrect busy timeout: %d",
			timeout,
		)
	}
}

// Verify that an incompatible database schema
// is rejected rather than silently overwritten.
func TestSQLiteFrontierUnsupportedVersion(t *testing.T) {
	ctx := context.Background()

	path := filepath.Join(
		t.TempDir(),
		"crawl.db",
	)

	frontier, err := NewSQLiteFrontier(
		ctx,
		path,
		1000,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = frontier.db.Exec(
		"PRAGMA user_version = 999",
	)

	if err != nil {
		frontier.Close()
		t.Fatal(err)
	}

	if err := frontier.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewSQLiteFrontier(
		ctx,
		path,
		1000,
	)

	if err == nil {
		reopened.Close()

		t.Fatal("unsupported schema version accepted")
	}
}

func TestSQLiteFrontierInvalidConfig(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		path  string
		limit int
	}{
		{"", 1000},
		{" ", 1000},
		{"crawl.db", 0},
		{"crawl.db", -1},
	}

	for _, tc := range tests {
		frontier, err := NewSQLiteFrontier(
			ctx,
			tc.path,
			tc.limit,
		)

		if err == nil {
			frontier.Close()

			t.Errorf(
				"accepted invalid configuration: %+v",
				tc,
			)
		}
	}
}
