package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"search-engine/internal/app/search"
	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
)

func createTestEngine(t testing.TB) *search.Engine {
	t.Helper()

	cfg := document.DefaultConfig()
	cfg.RemoveStopWords = true

	processor := document.NewProcessor(cfg)
	idx := index.New()

	docs := []document.Document{
		{
			Title:    "Go Performance",
			URL:      "https://example.com/go",
			Content:  "go is fast",
			Language: "en",
		},
		{
			Title:    "Go Concurrency",
			URL:      "https://example.com/concurrency",
			Content:  "go go is concurrent",
			Language: "en",
		},
		{
			Title:    "Rust Performance",
			URL:      "https://example.com/rust",
			Content:  "rust is fast",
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
		"test.sgidx",
	)

	if err := persistence.SaveFile(
		idx,
		path,
		cfg,
		persistence.FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	engine, _, err := search.LoadEngine(
		path,
		search.DefaultEngineConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return engine
}

func createTestServer(t testing.TB) *Server {
	t.Helper()

	s, err := New(
		createTestEngine(t),
		DefaultConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestNewServer(t *testing.T) {
	s := createTestServer(t)

	if s == nil {
		t.Fatal("expected server")
	}

	if s.Handler() == nil {
		t.Fatal("expected HTTP handler")
	}

	if s.http.Addr != s.config.Address {
		t.Fatal("incorrect server address")
	}

	if s.http.MaxHeaderBytes != s.config.MaxHeaderBytes {
		t.Fatal("incorrect header limit")
	}

	if s.http.ReadTimeout != s.config.ReadTimeout {
		t.Fatal("incorrect read timeout")
	}
}

func TestNewServerNilEngine(t *testing.T) {
	s, err := New(nil, DefaultConfig())

	if err == nil || s != nil {
		t.Fatal("expected nil engine error")
	}
}

func TestNewServerInvalidConfig(t *testing.T) {
	engine := createTestEngine(t)

	cfg := DefaultConfig()
	cfg.MaxResults = 0

	s, err := New(engine, cfg)

	if err == nil || s != nil {
		t.Fatal("expected configuration error")
	}
}

func TestServerShutdown(t *testing.T) {
	s := createTestServer(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)

	defer cancel()

	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestServerClose(t *testing.T) {
	s := createTestServer(t)

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestServerRunCancelled(t *testing.T) {
	engine := createTestEngine(t)

	cfg := DefaultConfig()
	cfg.Address = "127.0.0.1:0"

	s, err := New(engine, cfg)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	done := make(chan error, 1)

	go func() {
		done <- s.Run(ctx)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}

	case <-time.After(3 * time.Second):
		_ = s.Close()
		t.Fatal("server did not terminate")
	}
}

func TestServerHTTPIntegration(t *testing.T) {
	s := createTestServer(t)

	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	client := &http.Client{
		Timeout: 3 * time.Second,
	}

	response, err := client.Get(
		ts.URL + "/search?q=go",
	)

	if err != nil {
		t.Fatal(err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf(
			"unexpected status: %d",
			response.StatusCode,
		)
	}
}
