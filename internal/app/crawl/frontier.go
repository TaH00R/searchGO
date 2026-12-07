package crawl

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	frontierdb "search-engine/internal/crawl/frontier"
)

func requireAbsent(path string) error {
	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("refusing existing path: %s", path)
	}
	if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func openFrontier(ctx context.Context, mode, path string, capacity int) (frontierdb.TaskFrontier, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capacity <= 0 {
		return nil, fmt.Errorf("invalid frontier capacity")
	}
	switch mode {
	case "memory":
		return frontierdb.NewMemoryFrontierAdapter(capacity)
	case "sqlite":
		return openFreshSQLiteFrontier(ctx, path, capacity)
	default:
		return nil, fmt.Errorf("unsupported frontier backend: %s", mode)
	}
}

func openFreshSQLiteFrontier(ctx context.Context, path string, capacity int) (frontierdb.TaskFrontier, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" || capacity <= 0 {
		return nil, fmt.Errorf("invalid SQLite frontier configuration")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := requireAbsent(path + suffix); err != nil {
			return nil, err
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("creating fresh frontier database: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	frontier, err := frontierdb.NewSQLiteFrontier(ctx, path, capacity)
	if err != nil {
		return nil, fmt.Errorf("initializing SQLite frontier: %w", err)
	}
	return frontier, nil
}
