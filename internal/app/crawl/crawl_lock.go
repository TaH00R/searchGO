package crawl

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

func acquireCrawlLock(path string) (*flock.Flock, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(
		filepath.Dir(absolute),
		0755,
	); err != nil {
		return nil, err
	}

	lock := flock.New(absolute + ".lock")

	acquired, err := lock.TryLock()
	if err != nil {
		return nil, err
	}

	if !acquired {
		return nil, fmt.Errorf(
			"another crawler owns %s",
			absolute,
		)
	}

	return lock, nil
}
