package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"search-engine/internal/app/search"
)

func TestQueryTimeoutConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.QueryTimeout != 250*time.Millisecond {
		t.Fatal("incorrect default query timeout")
	}

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	for _, timeout := range []time.Duration{
		0,
		-time.Second,
		cfg.WriteTimeout,
		cfg.WriteTimeout + time.Second,
	} {
		options := cfg
		options.QueryTimeout = timeout

		if err := options.Validate(); err == nil {
			t.Fatalf(
				"accepted invalid timeout: %s",
				timeout,
			)
		}
	}
}

func TestSearchDeadlineError(t *testing.T) {
	recorder := httptest.NewRecorder()

	handled := writeSearchContextError(
		recorder,
		context.Background(),
		context.DeadlineExceeded,
	)

	if !handled {
		t.Fatal("deadline error was not handled")
	}

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf(
			"expected 504, got %d",
			recorder.Code,
		)
	}

	response := decodeResponse[ErrorResponse](
		t,
		recorder,
	)

	if response.Error != "query execution deadline exceeded" {
		t.Fatal("incorrect deadline error message")
	}
}

func TestSearchWrappedDeadlineError(t *testing.T) {
	recorder := httptest.NewRecorder()

	err := fmt.Errorf(
		"retrieval failed: %w",
		context.DeadlineExceeded,
	)

	if !writeSearchContextError(
		recorder,
		context.Background(),
		err,
	) {
		t.Fatal("wrapped deadline error was not handled")
	}

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatal("incorrect wrapped deadline status")
	}
}

func TestSearchParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	recorder := httptest.NewRecorder()

	handled := writeSearchContextError(
		recorder,
		ctx,
		context.Canceled,
	)

	if !handled {
		t.Fatal("parent cancellation was not handled")
	}

	if recorder.Body.Len() != 0 {
		t.Fatal("response written to cancelled client")
	}
}

func TestSearchInternalCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()

	handled := writeSearchContextError(
		recorder,
		context.Background(),
		context.Canceled,
	)

	if !handled {
		t.Fatal("internal cancellation was not handled")
	}

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatal("expected cancellation status 503")
	}
}

func TestSearchNonContextError(t *testing.T) {
	recorder := httptest.NewRecorder()

	handled := writeSearchContextError(
		recorder,
		context.Background(),
		errors.New("invalid search query"),
	)

	if handled {
		t.Fatal("ordinary error handled as cancellation")
	}

	if recorder.Body.Len() != 0 {
		t.Fatal("unexpected response body")
	}
}

func TestQueryTimeoutSuccess(t *testing.T) {
	cfg := DefaultConfig()
	cfg.QueryTimeout = 5 * time.Second

	s, err := New(
		createTestEngine(t),
		cfg,
	)

	if err != nil {
		t.Fatal(err)
	}

	recorder := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body.String())
	}

	response := decodeResponse[search.SearchResponse](
		t,
		recorder,
	)

	if response.TotalMatches != 2 {
		t.Fatal("incorrect search results")
	}

	if s.admission.Stats().Active != 0 {
		t.Fatal("admission permit leaked")
	}
}

func TestQueryTimeoutCancelledRequest(t *testing.T) {
	s := createTestServer(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	request := httptest.NewRequest(
		http.MethodGet,
		"/search?q=go",
		nil,
	).WithContext(ctx)

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(
		recorder,
		request,
	)

	if recorder.Body.Len() != 0 {
		t.Fatal("cancelled request returned response")
	}

	stats := s.admission.Stats()

	if stats.Active != 0 ||
		stats.Admitted != 0 ||
		stats.Cancelled != 1 {
		t.Fatalf(
			"incorrect admission statistics: %+v",
			stats,
		)
	}
}

func TestQueryTimeoutExpiredContext(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)

	defer cancel()

	opts, err := parseSearchOptions(
		url.Values{},
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	response, err := engine.SearchContext(
		ctx,
		"go",
		"en",
		opts,
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"expected deadline error, got %v",
			err,
		)
	}

	if len(response.Results) != 0 {
		t.Fatal("expired search returned results")
	}

	recorder := httptest.NewRecorder()

	if !writeSearchContextError(
		recorder,
		context.Background(),
		err,
	) {
		t.Fatal("deadline error was not handled")
	}

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatal("incorrect deadline status")
	}
}

func TestQueryTimeoutRecovery(t *testing.T) {
	cfg := DefaultConfig()
	cfg.QueryTimeout = 5 * time.Second
	cfg.MaxConcurrentSearches = 1

	s, err := New(
		createTestEngine(t),
		cfg,
	)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	request := httptest.NewRequest(
		http.MethodGet,
		"/search?q=go",
		nil,
	).WithContext(ctx)

	s.Handler().ServeHTTP(
		httptest.NewRecorder(),
		request,
	)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("server did not recover")
	}

	stats := s.admission.Stats()

	if stats.Active != 0 ||
		stats.Admitted != 1 ||
		stats.Completed != 1 ||
		stats.Cancelled != 1 {
		t.Fatalf(
			"incorrect recovery statistics: %+v",
			stats,
		)
	}
}

func TestQueryTimeoutDefaultResultLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxResults = 1

	s, err := New(
		createTestEngine(t),
		cfg,
	)

	if err != nil {
		t.Fatal(err)
	}

	recorder := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body.String())
	}

	response := decodeResponse[search.SearchResponse](
		t,
		recorder,
	)

	if len(response.Results) != 1 {
		t.Fatal("default limit exceeded configured maximum")
	}

	if response.TotalMatches != 2 {
		t.Fatal("result limit changed exact match count")
	}

	rejected := performRequest(
		s,
		http.MethodGet,
		"/search?q=go&k=2",
	)

	if rejected.Code != http.StatusBadRequest {
		t.Fatal("explicit excessive limit was accepted")
	}
}

func TestQueryTimeoutPruningRankValidation(t *testing.T) {
	for _, strategy := range []string{
		"maxscore",
		"wand",
		"blockmax",
	} {
		params := url.Values{
			"mode":        {"or"},
			"rank":        {"tfidf"},
			"strategy":    {strategy},
			"exact_count": {"false"},
		}

		if _, err := parseSearchOptions(
			params,
			100,
		); err == nil {
			t.Fatalf(
				"accepted TF-IDF with %s",
				strategy,
			)
		}
	}
}

func BenchmarkQueryTimeoutContext(b *testing.B) {
	parent := context.Background()
	timeout := 250 * time.Millisecond

	b.ReportAllocs()

	for b.Loop() {
		ctx, cancel := context.WithTimeout(
			parent,
			timeout,
		)

		if err := ctx.Err(); err != nil {
			cancel()
			b.Fatal(err)
		}

		cancel()
	}
}
