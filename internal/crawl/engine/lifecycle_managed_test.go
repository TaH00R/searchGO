package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	storage "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	"search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
)

func TestLifecycleManagedPauseStopResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var requests atomic.Int64
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			integrationRobots(w)
			return
		}
		requests.Add(1)
		switch r.URL.Path {
		case "/":
			select {
			case entered <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			integrationHTML(w, `First unique page <a href="/next">Next</a>`)
		case "/next":
			integrationHTML(w, "Second unique page")
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	defer cancel()
	config := integrationConfig([]string{site.URL}, 2)
	config.ManagedCorpus = true
	dir := t.TempDir()
	path := filepath.Join(dir, "documents.jsonl")
	dbPath := filepath.Join(dir, "frontier.db")
	fingerprint, err := CrawlConfigFingerprint(config)
	if err != nil {
		t.Fatal(err)
	}
	f, err := frontier.NewSQLiteFrontier(ctx, dbPath, config.MaxDiscovered)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.BindCorpus(ctx, path, fingerprint); err != nil {
		t.Fatal(err)
	}
	documents, err := storage.NewExclusiveStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	defer documents.Close()
	config.Frontier = f
	makeEngine := func(cfg Config, corpus *storage.Storage) *Crawler {
		t.Helper()
		client := fetch.NewFetcher(5*time.Second, "TestBot/1.0", 1024*1024)
		rules := robotrules.NewRobotsManager("TestBot/1.0", "TestBot", 0)
		t.Cleanup(client.CloseIdleConnections)
		t.Cleanup(rules.CloseIdleConnections)
		engine, err := NewCrawler(cfg, client, rules, corpus)
		if err != nil {
			t.Fatal(err)
		}
		return engine
	}
	engine := makeEngine(config, documents)
	if engine.LiveStats().Stored != 0 {
		t.Fatal("idle statistics are not empty")
	}
	done := make(chan error, 1)
	exited := make(chan struct{})
	go func() { defer close(exited); _, err := engine.Run(ctx); done <- err }()
	defer func() { cancel(); <-exited }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("initial request did not start")
	}
	if err := engine.Pause(); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitForLifecycleState(t, engine, StatePaused)
	if s := engine.LiveStats(); s.Stored != 1 || s.TotalStored() != 1 || s.Discovered != 2 {
		t.Fatalf("bad paused snapshot: %+v", s)
	}
	if requests.Load() != 1 {
		t.Fatal("unexpected request while paused")
	}
	if err := engine.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-ctx.Done():
		t.Fatal("paused crawler did not stop")
	}
	if engine.State() != StateFinished || engine.LiveStats().FinishedAt.IsZero() {
		t.Fatal("missing final state or statistics")
	}
	if err := documents.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	recovery, err := storage.InspectDocumentStorage(path)
	if err != nil || recovery.Documents != 1 {
		t.Fatalf("invalid persisted corpus: %v", err)
	}
	resumedFrontier, err := frontier.NewSQLiteFrontier(ctx, dbPath, config.MaxDiscovered)
	if err != nil {
		t.Fatal(err)
	}
	defer resumedFrontier.Close()
	if err := resumedFrontier.ValidateCorpus(ctx, path, fingerprint); err != nil {
		t.Fatal(err)
	}
	resumedStorage, err := storage.OpenRecoveredStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	defer resumedStorage.Close()
	if count, err := resumedFrontier.ReconcileDocuments(ctx, recovery); err != nil || count != 0 {
		t.Fatalf("unexpected reconciliation: %d %v", count, err)
	}
	if count, err := resumedFrontier.Recover(ctx); err != nil || count != 0 {
		t.Fatalf("unexpected in-progress tasks: %d %v", count, err)
	}
	config.Frontier = resumedFrontier
	config.Resume = true
	resumed := makeEngine(config, resumedStorage)
	if s := resumed.LiveStats(); s.Recovered != 1 || s.Stored != 0 {
		t.Fatalf("bad recovered snapshot: %+v", s)
	}
	stats, err := resumed.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Stored != 1 || stats.Recovered != 1 || stats.TotalStored() != 2 || requests.Load() != 2 {
		t.Fatalf("resume mismatch: %+v, requests=%d", stats, requests.Load())
	}
	assertIntegrationAccounting(t, stats)
	if err := resumedStorage.Sync(); err != nil {
		t.Fatal(err)
	}
	final, err := storage.InspectDocumentStorage(path)
	if err != nil || final.Documents != 2 {
		t.Fatalf("bad final corpus: %v", err)
	}
	if count, err := resumedFrontier.ReconcileDocuments(ctx, final); err != nil || count != 0 {
		t.Fatalf("bad final acknowledgements: %d %v", count, err)
	}
}
