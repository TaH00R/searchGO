package crawler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCrawlerRetrySuccess(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			attempt := requests.Add(1)

			if attempt <= 2 {
				w.WriteHeader(
					http.StatusServiceUnavailable,
				)
				return
			}

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			fmt.Fprint(
				w,
				"<html><body>Recovered document</body></html>",
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  5 * time.Millisecond,
		MaxDelay:   50 * time.Millisecond,
	}

	engine, _, _ := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if requests.Load() != 3 {
		t.Fatalf(
			"expected 3 requests, got %d",
			requests.Load(),
		)
	}

	if stats.Stored != 1 ||
		stats.Retried != 2 ||
		stats.Failed != 0 ||
		stats.Attempted != 3 ||
		stats.Discovered != 1 {

		t.Fatalf(
			"incorrect retry accounting: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
}

func TestCrawlerRetryExhaustion(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requests.Add(1)

			w.WriteHeader(
				http.StatusServiceUnavailable,
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	engine, _, _ := newTestCoordinator(t, config)

	stats := runTestCoordinator(t, engine)

	if requests.Load() != 4 {
		t.Fatalf(
			"expected 4 requests, got %d",
			requests.Load(),
		)
	}

	if stats.Attempted != 4 ||
		stats.Retried != 3 ||
		stats.Failed != 1 ||
		stats.RetryExhausted != 1 ||
		stats.Stored != 0 ||
		stats.Discovered != 1 {

		t.Fatalf("incorrect statistics: %+v", stats)
	}

	assertIntegrationAccounting(t, stats)
}

func TestCrawlerNoRetryOn404(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requests.Add(1)

			http.NotFound(w, r)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	engine, _, _ := newTestCoordinator(t, config)

	stats := runTestCoordinator(t, engine)

	if requests.Load() != 1 {
		t.Fatal("404 response was retried")
	}

	if stats.Attempted != 1 ||
		stats.Failed != 1 ||
		stats.Retried != 0 ||
		stats.RetryExhausted != 0 {

		t.Fatalf("incorrect statistics: %+v", stats)
	}

	assertIntegrationAccounting(t, stats)
}

func TestCrawlerRetryAfter(t *testing.T) {
	var requests atomic.Int64

	var firstRequest time.Time
	var secondRequest time.Time

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			attempt := requests.Add(1)

			if attempt == 1 {
				firstRequest = time.Now()

				w.Header().Set("Retry-After", "1")

				w.WriteHeader(
					http.StatusTooManyRequests,
				)

				return
			}

			secondRequest = time.Now()

			integrationHTML(
				w,
				"Successfully recovered document",
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 1,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	engine, _, _ := newTestCoordinator(t, config)

	stats := runTestCoordinator(t, engine)

	// Stop the server and wait for its handlers
	// before reading their timestamps.
	server.Close()

	if requests.Load() != 2 {
		t.Fatal("expected exactly two requests")
	}

	elapsed := secondRequest.Sub(firstRequest)

	if elapsed < time.Second {
		t.Fatalf(
			"Retry-After violated: %v",
			elapsed,
		)
	}

	if stats.Stored != 1 || stats.Retried != 1 {
		t.Fatalf("incorrect statistics: %+v", stats)
	}

	t.Logf("Retry-After respected: %v", elapsed)

	assertIntegrationAccounting(t, stats)
}

func TestCrawlerRetryOriginIsolation(t *testing.T) {
	var requestsA atomic.Int64
	var requestsB atomic.Int64

	var sequence atomic.Int64

	var firstA atomic.Int64
	var retryA atomic.Int64
	var orderB atomic.Int64

	serverA := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			order := sequence.Add(1)

			if requestsA.Add(1) == 1 {
				firstA.Store(order)

				w.Header().Set("Retry-After", "1")

				w.WriteHeader(
					http.StatusTooManyRequests,
				)

				return
			}

			retryA.Store(order)

			integrationHTML(w, "Document A")
		}),
	)

	defer serverA.Close()

	serverB := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requestsB.Add(1)
			orderB.Store(sequence.Add(1))

			integrationHTML(w, "Document B")
		}),
	)

	defer serverB.Close()

	config := integrationConfig(
		[]string{serverA.URL, serverB.URL},
		2,
	)

	config.Workers = 1

	engine, _, _ := newTestCoordinator(t, config)

	stats := runTestCoordinator(t, engine)

	if requestsA.Load() != 2 ||
		requestsB.Load() != 1 {

		t.Fatal("incorrect request counts")
	}

	if !(firstA.Load() < orderB.Load() &&
		orderB.Load() < retryA.Load()) {

		t.Fatalf(
			"incorrect scheduling order: A=%d B=%d retryA=%d",
			firstA.Load(),
			orderB.Load(),
			retryA.Load(),
		)
	}

	if stats.Stored != 2 ||
		stats.Retried != 1 {

		t.Fatalf("incorrect statistics: %+v", stats)
	}

	assertIntegrationAccounting(t, stats)
}

func TestCrawlerRetryCancellation(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requests.Add(1)

			w.Header().Set("Retry-After", "60")

			w.WriteHeader(
				http.StatusTooManyRequests,
			)
		}),
	)

	defer server.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	config.ProgressInterval = 10 * time.Millisecond

	config.OnProgress = func(stats CrawlStats) {
		if stats.Retried > 0 {
			cancel()
		}
	}

	engine, _, _ := newTestCoordinator(t, config)

	start := time.Now()

	stats, err := engine.Run(ctx)

	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}

	if requests.Load() != 1 {
		t.Fatal("unexpected retry request")
	}

	if stats.Retried != 1 {
		t.Fatal("retry was not scheduled")
	}

	if elapsed >= 5*time.Second {
		t.Fatalf("cancellation took too long: %v", elapsed)
	}

	assertIntegrationAccounting(t, stats)

	t.Logf("Cancelled during cooldown in %v", elapsed)
}
func TestCrawlerRetryAttemptLimit(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requests.Add(1)

			w.WriteHeader(
				http.StatusInternalServerError,
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		1,
	)

	config.MaxAttempts = 2

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 10,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	engine, _, _ := newTestCoordinator(t, config)

	stats := runTestCoordinator(t, engine)

	if requests.Load() != 2 ||
		stats.Attempted != 2 ||
		stats.Retried != 1 ||
		stats.Failed != 1 ||
		stats.RetryExhausted != 0 {

		t.Fatalf("incorrect statistics: %+v", stats)
	}

	assertIntegrationAccounting(t, stats)
}
