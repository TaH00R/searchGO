package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"search-engine/internal/app/search"
	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
)

const testReloadToken = "test-token-0123456789-abcdefghijklmnopqrstuvwxyz"

func createReloadIndex(t testing.TB) string {
	t.Helper()

	cfg := document.DefaultConfig()
	cfg.RemoveStopWords = true

	processor := document.NewProcessor(cfg)
	idx := index.New()

	docs := []document.Document{
		{
			Title:    "Go Systems",
			Content:  "go systems",
			URL:      "https://example.com/systems",
			Language: "en",
		},
		{
			Title:    "Go Search",
			Content:  "go search",
			URL:      "https://example.com/search",
			Language: "en",
		},
		{
			Title:    "Go Networking",
			Content:  "go networking",
			URL:      "https://example.com/networking",
			Language: "en",
		},
		{
			Title:    "Rust Memory",
			Content:  "rust memory",
			URL:      "https://example.com/memory",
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

func createReloadServer(t testing.TB) *Server {
	t.Helper()

	s, err := NewWithReload(
		createTestEngine(t),
		DefaultConfig(),
		ReloadConfig{
			IndexPath:    createReloadIndex(t),
			Token:        testReloadToken,
			EngineConfig: search.DefaultEngineConfig(),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	return s
}

func performReload(
	s *Server,
	token string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		http.MethodPost,
		"/admin/reload",
		nil,
	)

	if token != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(recorder, request)

	return recorder
}

func TestReloadConfig(t *testing.T) {
	cfg := ReloadConfig{}

	if cfg.Enabled() {
		t.Fatal("reload should be disabled")
	}

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	cfg = ReloadConfig{
		IndexPath:    "index.sgidx",
		Token:        testReloadToken,
		EngineConfig: search.DefaultEngineConfig(),
	}

	if !cfg.Enabled() {
		t.Fatal("reload should be enabled")
	}

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		change func(*ReloadConfig)
	}{
		{
			"EmptyPath",
			func(c *ReloadConfig) {
				c.IndexPath = ""
			},
		},
		{
			"ShortToken",
			func(c *ReloadConfig) {
				c.Token = "short"
			},
		},
		{
			"InvalidBM25",
			func(c *ReloadConfig) {
				c.EngineConfig.BM25.K1 = -1
			},
		},
		{
			"InvalidPlanner",
			func(c *ReloadConfig) {
				c.EngineConfig.Planner.BlockSize = 0
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			options := cfg
			tc.change(&options)

			if err := options.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestReloadDisabled(t *testing.T) {
	s := createTestServer(t)

	recorder := performReload(s, testReloadToken)

	if recorder.Code != http.StatusNotFound {
		t.Fatal("reload endpoint should be disabled")
	}
}

func TestReloadUnauthorized(t *testing.T) {
	s := createReloadServer(t)

	for _, token := range []string{
		"",
		"incorrect-token",
		"test-token",
	} {
		recorder := performReload(s, token)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf(
				"expected 401, got %d",
				recorder.Code,
			)
		}
	}

	if s.snapshots.Current().Generation() != 1 {
		t.Fatal("unauthorized request changed snapshot")
	}
}

func TestReloadInvalidRequests(t *testing.T) {
	s := createReloadServer(t)

	tests := []*http.Request{
		httptest.NewRequest(
			http.MethodPost,
			"/admin/reload?path=other.sgidx",
			nil,
		),
		httptest.NewRequest(
			http.MethodPost,
			"/admin/reload",
			strings.NewReader(`{"path":"other.sgidx"}`),
		),
	}

	for _, request := range tests {
		request.Header.Set(
			"Authorization",
			"Bearer "+testReloadToken,
		)

		recorder := httptest.NewRecorder()

		s.Handler().ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Fatal("expected invalid reload request")
		}
	}

	if s.snapshots.Current().Generation() != 1 {
		t.Fatal("invalid request changed snapshot")
	}
}

func TestReloadSuccess(t *testing.T) {
	s := createReloadServer(t)

	before := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	initial := decodeResponse[search.SearchResponse](
		t,
		before,
	)

	if initial.TotalMatches != 2 {
		t.Fatal("incorrect initial match count")
	}

	recorder := performReload(s, testReloadToken)

	if recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body.String())
	}

	reloaded := decodeResponse[ReloadResponse](
		t,
		recorder,
	)

	if reloaded.Status != "reloaded" ||
		reloaded.Generation != 2 ||
		reloaded.Documents != 4 {
		t.Fatal("incorrect reload response")
	}

	after := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	actual := decodeResponse[search.SearchResponse](
		t,
		after,
	)

	if actual.TotalMatches != 3 {
		t.Fatal("replacement index not serving requests")
	}

	if after.Header().Get("X-Index-Generation") != "2" {
		t.Fatal("incorrect generation header")
	}
}

func TestReloadFailure(t *testing.T) {
	s := createReloadServer(t)

	previous := s.snapshots.Current()

	if err := os.Remove(s.reload.IndexPath); err != nil {
		t.Fatal(err)
	}

	recorder := performReload(s, testReloadToken)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatal("expected reload failure")
	}

	if s.snapshots.Current() != previous {
		t.Fatal("failed reload changed snapshot")
	}

	response := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	result := decodeResponse[search.SearchResponse](
		t,
		response,
	)

	if result.TotalMatches != 2 {
		t.Fatal("previous index is not serving")
	}
}

func TestReloadCorruptedIndex(t *testing.T) {
	s := createReloadServer(t)

	previous := s.snapshots.Current()

	if err := os.WriteFile(
		s.reload.IndexPath,
		[]byte("invalid-index-data"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	recorder := performReload(s, testReloadToken)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatal("expected corrupted index failure")
	}

	if s.snapshots.Current() != previous {
		t.Fatal("corrupted index replaced active snapshot")
	}
}

func TestReloadConflict(t *testing.T) {
	s := createReloadServer(t)

	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	recorder := performReload(s, testReloadToken)

	if recorder.Code != http.StatusConflict {
		t.Fatal("expected concurrent reload rejection")
	}
}

func TestStatsGeneration(t *testing.T) {
	s := createReloadServer(t)

	for generation := uint64(1); generation <= 2; generation++ {
		recorder := performRequest(
			s,
			http.MethodGet,
			"/stats",
		)

		stats := decodeResponse[StatsResponse](
			t,
			recorder,
		)

		if stats.Generation != generation {
			t.Fatal("incorrect stats generation")
		}

		if stats.LoadedAt.IsZero() {
			t.Fatal("missing snapshot publication time")
		}

		expected := strconv.FormatUint(generation, 10)

		if recorder.Header().Get(
			"X-Index-Generation",
		) != expected {
			t.Fatal("incorrect generation header")
		}

		if generation == 1 {
			reload := performReload(s, testReloadToken)

			if reload.Code != http.StatusOK {
				t.Fatal(reload.Body.String())
			}
		}
	}
}

func TestConcurrentReloadAndSearch(t *testing.T) {
	s := createReloadServer(t)

	const readers = 32
	const iterations = 100
	const reloads = 10

	var wg sync.WaitGroup

	errors := make(chan error, readers+1)
	start := make(chan struct{})

	for worker := 0; worker < readers; worker++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			<-start

			for i := 0; i < iterations; i++ {
				recorder := performRequest(
					s,
					http.MethodGet,
					"/search?q=go",
				)

				if recorder.Code != http.StatusOK {
					errors <- fmt.Errorf(
						"worker %d: unexpected status %d",
						id,
						recorder.Code,
					)

					return
				}

				generation, err := strconv.ParseUint(
					recorder.Header().Get(
						"X-Index-Generation",
					),
					10,
					64,
				)

				if err != nil || generation == 0 {
					errors <- fmt.Errorf(
						"worker %d: invalid generation",
						id,
					)

					return
				}

				var response search.SearchResponse

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&response,
				); err != nil {
					errors <- err
					return
				}

				expected := 2

				if generation > 1 {
					expected = 3
				}

				if response.TotalMatches != expected {
					errors <- fmt.Errorf(
						"worker %d: generation %d returned %d matches, expected %d",
						id,
						generation,
						response.TotalMatches,
						expected,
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

		for i := 0; i < reloads; i++ {
			recorder := performReload(
				s,
				testReloadToken,
			)

			if recorder.Code != http.StatusOK {
				errors <- fmt.Errorf(
					"reload failed: %s",
					recorder.Body.String(),
				)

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

	if s.snapshots.Current().Generation() != reloads+1 {
		t.Fatal("incorrect final generation")
	}
}
