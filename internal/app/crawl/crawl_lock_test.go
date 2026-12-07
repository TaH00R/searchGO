package crawl

import (
	"path/filepath"
	"testing"
)

func TestCrawlLockExclusiveOwnership(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"frontier.db",
	)

	first, err := acquireCrawlLock(path)

	if err != nil {
		t.Fatal(err)
	}

	defer first.Unlock()

	second, err := acquireCrawlLock(path)

	if err == nil {
		second.Unlock()
		t.Fatal("second owner acquired lock")
	}

	if err := first.Unlock(); err != nil {
		t.Fatal(err)
	}

	third, err := acquireCrawlLock(path)

	if err != nil {
		t.Fatal(
			"released lock could not be reacquired",
			err,
		)
	}

	defer third.Unlock()
}
