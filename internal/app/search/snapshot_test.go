package search

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
)

func createReplacementIndex(t testing.TB) string {
	t.Helper()

	cfg := document.DefaultConfig()
	cfg.RemoveStopWords = true

	processor := document.NewProcessor(cfg)
	idx := index.New()

	docs := []document.Document{
		{
			Title:    "Go Systems",
			URL:      "https://example.com/systems",
			Content:  "go systems programming",
			Language: "en",
		},
		{
			Title:    "Go Networking",
			URL:      "https://example.com/networking",
			Content:  "go network services",
			Language: "en",
		},
		{
			Title:    "Go Search",
			URL:      "https://example.com/search",
			Content:  "go search engine",
			Language: "en",
		},
		{
			Title:    "Rust Memory",
			URL:      "https://example.com/memory",
			Content:  "rust memory safety",
			Language: "en",
		},
	}

	for _, doc := range docs {
		processed, err := processor.ProcessDocument(doc)

		if err != nil {
			t.Fatal(err)
		}

		idx.AddDocument(processed)
	}

	path := filepath.Join(
		t.TempDir(),
		"replacement.sgidx",
	)

	if err := persistence.SaveFile(
		idx,
		path,
		cfg,
		persistence.FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	return path
}

func createReplacementEngine(t testing.TB) *Engine {
	t.Helper()

	engine, _, err := LoadEngine(
		createReplacementIndex(t),
		DefaultEngineConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return engine
}

func createTestSnapshotManager(
	t testing.TB,
) *SnapshotManager {
	t.Helper()

	manager, err := NewSnapshotManager(
		createTestEngine(t),
	)

	if err != nil {
		t.Fatal(err)
	}

	return manager
}

func TestNewSnapshotManager(t *testing.T) {
	manager := createTestSnapshotManager(t)

	snapshot := manager.Current()

	if snapshot == nil {
		t.Fatal("missing initial snapshot")
	}

	if snapshot.Engine() == nil {
		t.Fatal("missing initial engine")
	}

	if snapshot.Generation() != 1 {
		t.Fatal("incorrect initial generation")
	}

	if snapshot.LoadedAt().IsZero() {
		t.Fatal("missing publication time")
	}

	if snapshot.Engine().Stats().Documents != 3 {
		t.Fatal("incorrect initial document count")
	}
}

func TestNewSnapshotManagerNilEngine(t *testing.T) {
	manager, err := NewSnapshotManager(nil)

	if err == nil || manager != nil {
		t.Fatal("expected nil engine error")
	}
}

func TestSnapshotReplace(t *testing.T) {
	manager := createTestSnapshotManager(t)

	previous := manager.Current()

	replacement := createReplacementEngine(t)

	current, err := manager.Replace(replacement)
	if err != nil {
		t.Fatal(err)
	}

	if current.Generation() != 2 {
		t.Fatal("incorrect replacement generation")
	}

	if manager.Current() != current {
		t.Fatal("replacement was not published")
	}

	if current.Engine() != replacement {
		t.Fatal("incorrect replacement engine")
	}

	if current.Engine().Stats().Documents != 4 {
		t.Fatal("incorrect replacement document count")
	}

	if previous.Engine().Stats().Documents != 3 {
		t.Fatal("previous snapshot was modified")
	}

	if current.LoadedAt().Before(previous.LoadedAt()) {
		t.Fatal("incorrect publication time")
	}
}

func TestSnapshotReplaceNil(t *testing.T) {
	manager := createTestSnapshotManager(t)

	previous := manager.Current()

	snapshot, err := manager.Replace(nil)

	if err == nil || snapshot != nil {
		t.Fatal("expected nil replacement error")
	}

	if manager.Current() != previous {
		t.Fatal("failed replacement changed snapshot")
	}
}

func TestSnapshotReload(t *testing.T) {
	manager := createTestSnapshotManager(t)

	path := createReplacementIndex(t)

	snapshot, stats, err := manager.Reload(
		path,
		DefaultEngineConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if snapshot.Generation() != 2 {
		t.Fatal("incorrect generation")
	}

	if snapshot.Engine().Stats().Documents != 4 {
		t.Fatal("incorrect document count")
	}

	if manager.Current() != snapshot {
		t.Fatal("snapshot was not published")
	}

	if stats.LoadDuration < 0 ||
		stats.InitDuration < 0 {
		t.Fatal("invalid initialization timings")
	}
}

func TestSnapshotReloadFailure(t *testing.T) {
	manager := createTestSnapshotManager(t)

	previous := manager.Current()

	path := filepath.Join(
		t.TempDir(),
		"missing.sgidx",
	)

	snapshot, _, err := manager.Reload(
		path,
		DefaultEngineConfig(),
	)

	if err == nil || snapshot != nil {
		t.Fatal("expected reload error")
	}

	if manager.Current() != previous {
		t.Fatal("failed reload changed active snapshot")
	}

	if manager.Current().Generation() != 1 {
		t.Fatal("failed reload changed generation")
	}
}

func TestSnapshotReloadInvalidConfig(t *testing.T) {
	manager := createTestSnapshotManager(t)

	previous := manager.Current()

	path := createReplacementIndex(t)

	cfg := DefaultEngineConfig()
	cfg.BM25.K1 = -1

	snapshot, _, err := manager.Reload(path, cfg)

	if err == nil || snapshot != nil {
		t.Fatal("expected invalid configuration error")
	}

	if manager.Current() != previous {
		t.Fatal("invalid reload changed active snapshot")
	}
}

func TestSnapshotOldReaderIsolation(t *testing.T) {
	manager := createTestSnapshotManager(t)

	old := manager.Current()

	replacement := createReplacementEngine(t)

	current, err := manager.Replace(replacement)
	if err != nil {
		t.Fatal(err)
	}

	opts := retrieval.DefaultAdaptiveSearchOptions()

	oldResponse, err := old.Engine().Search(
		"go",
		"en",
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	newResponse, err := current.Engine().Search(
		"go",
		"en",
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	if oldResponse.TotalMatches != 2 {
		t.Fatal("incorrect old snapshot results")
	}

	if newResponse.TotalMatches != 3 {
		t.Fatal("incorrect new snapshot results")
	}

	if old.Generation() != 1 ||
		current.Generation() != 2 {
		t.Fatal("incorrect snapshot generations")
	}
}

func TestSnapshotConcurrentReadersAndWriters(t *testing.T) {
	manager := createTestSnapshotManager(t)

	first := manager.Current().Engine()
	second := createReplacementEngine(t)

	const readers = 32
	const iterations = 100
	const replacements = 100

	opts := retrieval.DefaultAdaptiveSearchOptions()

	var wg sync.WaitGroup

	errors := make(chan error, readers+1)
	start := make(chan struct{})

	for worker := 0; worker < readers; worker++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			<-start

			for i := 0; i < iterations; i++ {
				snapshot := manager.Current()

				if snapshot == nil {
					errors <- fmt.Errorf(
						"worker %d: nil snapshot",
						id,
					)

					return
				}

				engine := snapshot.Engine()
				stats := engine.Stats()

				response, err := engine.Search(
					"go",
					"en",
					opts,
				)

				if err != nil {
					errors <- err
					return
				}

				switch stats.Documents {
				case 3:
					if response.TotalMatches != 2 {
						errors <- fmt.Errorf(
							"worker %d: inconsistent first snapshot",
							id,
						)

						return
					}

				case 4:
					if response.TotalMatches != 3 {
						errors <- fmt.Errorf(
							"worker %d: inconsistent second snapshot",
							id,
						)

						return
					}

				default:
					errors <- fmt.Errorf(
						"worker %d: unexpected document count",
						id,
					)

					return
				}
			}
		}(worker)
	}

	wg.Add(1)

	go func() {
		defer wg.Done()

		<-start

		for i := 0; i < replacements; i++ {
			engine := first

			if i%2 == 0 {
				engine = second
			}

			if _, err := manager.Replace(engine); err != nil {
				errors <- err
				return
			}
		}
	}()

	close(start)

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}

	if manager.Current().Generation() != replacements+1 {
		t.Fatal("incorrect final generation")
	}
}

func TestSnapshotConcurrentWriters(t *testing.T) {
	manager := createTestSnapshotManager(t)

	engine := createReplacementEngine(t)

	const workers = 16
	const iterations = 100

	var wg sync.WaitGroup

	errors := make(chan error, workers)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				if _, err := manager.Replace(engine); err != nil {
					errors <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}

	expected := uint64(1 + workers*iterations)

	if manager.Current().Generation() != expected {
		t.Fatalf(
			"expected generation %d, got %d",
			expected,
			manager.Current().Generation(),
		)
	}
}

func BenchmarkSnapshotCurrent(b *testing.B) {
	manager := createTestSnapshotManager(b)

	b.ReportAllocs()

	for b.Loop() {
		if manager.Current() == nil {
			b.Fatal("missing snapshot")
		}
	}
}

func BenchmarkSnapshotCurrentParallel(b *testing.B) {
	manager := createTestSnapshotManager(b)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if manager.Current() == nil {
				b.Error("missing snapshot")
				return
			}
		}
	})
}

func BenchmarkSnapshotReplace(b *testing.B) {
	manager := createTestSnapshotManager(b)

	engine := createReplacementEngine(b)

	b.ReportAllocs()

	for b.Loop() {
		if _, err := manager.Replace(engine); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSnapshotSearch(b *testing.B) {
	engine := loadBenchmarkEngine(b)

	manager, err := NewSnapshotManager(engine)
	if err != nil {
		b.Fatal(err)
	}

	opts := retrieval.DefaultAdaptiveSearchOptions()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		snapshot := manager.Current()

		if _, err := snapshot.Engine().Search(
			"new york",
			"en",
			opts,
		); err != nil {
			b.Fatal(err)
		}
	}

	b.StopTimer()

	b.ReportMetric(
		float64(b.N)/b.Elapsed().Seconds(),
		"queries/sec",
	)
}
