package crawl

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"search-engine/internal/crawl/frontier"
)

func TestOpenMemoryFrontier(t *testing.T) {
	f, err := openFrontier(context.Background(), "memory", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, ok := f.(*frontier.MemoryFrontierAdapter); !ok || f.Capacity() != 100 {
		t.Fatal("incorrect backend or capacity")
	}
}
func TestOpenFreshSQLiteFrontier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frontier.db")
	f, err := openFrontier(context.Background(), "sqlite", path, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, ok := f.(*frontier.SQLiteFrontier); !ok {
		t.Fatal("incorrect backend")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
func TestRejectExistingSQLiteFrontier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frontier.db")
	original := []byte("existing database contents")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openFrontier(context.Background(), "sqlite", path, 100)
	if err == nil {
		f.Close()
		t.Fatal("existing database accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) {
		t.Fatal("existing database modified", err)
	}
}
func TestOpenFrontierInvalidBackend(t *testing.T) {
	f, err := openFrontier(context.Background(), "invalid", "", 100)
	if err == nil {
		f.Close()
		t.Fatal("invalid backend accepted")
	}
}
func TestRejectExistingSQLiteSidecar(t *testing.T) {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		t.Run(suffix, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "frontier.db")
			if err := os.WriteFile(path+suffix, []byte("existing sidecar"), 0600); err != nil {
				t.Fatal(err)
			}
			f, err := openFrontier(context.Background(), "sqlite", path, 100)
			if err == nil {
				f.Close()
				t.Fatal("sidecar accepted")
			}
			if _, err := os.Stat(path + suffix); err != nil {
				t.Fatal(err)
			}
		})
	}
}
