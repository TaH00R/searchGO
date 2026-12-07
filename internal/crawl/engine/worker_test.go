package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	storage "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	"search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
	"search-engine/internal/urlutil"
)

func newTestWorker(
	t *testing.T,
	scope func(string) bool,
) *Worker {
	t.Helper()

	fetcher := fetch.NewFetcher(
		5*time.Second,
		"TestBot/1.0",
		1024*1024,
	)

	robots := robotrules.NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	t.Cleanup(fetcher.CloseIdleConnections)
	t.Cleanup(robots.CloseIdleConnections)

	return NewWorker(fetcher, robots, scope)
}

func TestWorkerSuccess(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, "User-agent: *\nAllow: /\n")
				return
			}

			w.Header().Set("Content-Type", "text/html")

			fmt.Fprint(w, `
<html>
<head>
    <title>Search Engine</title>
</head>
<body>
    <p>Introduction to search engines.</p>
    <a href="/next">Next page</a>
</body>
</html>
`)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(raw string) bool {
			origin, err := urlutil.Origin(raw)
			return err == nil && origin == server.URL
		},
	)

	result := worker.Process(
		context.Background(),
		frontier.CrawlTask{
			URL:   server.URL,
			Depth: 2,
		},
	)

	if result.Status != StatusSuccess {
		t.Fatalf(
			"unexpected status: %d, error: %v",
			result.Status,
			result.Err,
		)
	}

	if !result.Downloaded || result.Bytes <= 0 {
		t.Fatal("incorrect download metrics")
	}

	if result.Document == nil {
		t.Fatal("missing document")
	}

	if result.Document.Title != "Search Engine" {
		t.Fatal("incorrect document title")
	}

	if result.Document.Depth != 2 {
		t.Fatal("incorrect document depth")
	}

	if result.Document.ContentHash !=
		storage.ContentHash(result.Document.Text) {

		t.Fatal("incorrect content hash")
	}

	if len(result.Links) != 1 {
		t.Fatalf(
			"expected 1 link, got %d",
			len(result.Links),
		)
	}

	if result.Links[0] != server.URL+"/next" {
		t.Fatal("incorrect normalized link")
	}
}

func TestWorkerScopeBlocked(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(string) bool {
			return false
		},
	)

	result := worker.Process(
		context.Background(),
		frontier.CrawlTask{URL: server.URL},
	)

	if result.Status != StatusBlocked {
		t.Fatal("out-of-scope task was accepted")
	}

	if requests.Load() != 0 {
		t.Fatal("out-of-scope HTTP request was made")
	}
}

func TestWorkerRobotsBlocked(t *testing.T) {
	var pageRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, `
User-agent: *
Disallow: /private/
`)
				return
			}

			pageRequests.Add(1)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	result := worker.Process(
		context.Background(),
		frontier.CrawlTask{
			URL: server.URL + "/private/page",
		},
	)

	if result.Status != StatusBlocked {
		t.Fatal("robots restriction was ignored")
	}

	if result.BlockOrigin {
		t.Fatal("entire origin should not be blocked")
	}

	if pageRequests.Load() != 0 {
		t.Fatal("disallowed page was downloaded")
	}
}

func TestWorkerRobotsFailure(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.WriteHeader(
				http.StatusServiceUnavailable,
			)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	result := worker.Process(
		context.Background(),
		frontier.CrawlTask{URL: server.URL},
	)

	if result.Status != StatusBlocked ||
		!result.BlockOrigin ||
		result.Err == nil {

		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestWorkerHTTPFailure(t *testing.T) {
	tests := []struct {
		status      int
		blockOrigin bool
	}{
		{http.StatusNotFound, false},
		{http.StatusInternalServerError, false},
		{http.StatusTooManyRequests, false},
		{http.StatusServiceUnavailable, false},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			server := httptest.NewServer(
				http.HandlerFunc(func(
					w http.ResponseWriter,
					r *http.Request,
				) {
					if r.URL.Path == "/robots.txt" {
						fmt.Fprint(
							w,
							"User-agent: *\nAllow: /\n",
						)
						return
					}

					w.WriteHeader(tc.status)
				}),
			)

			defer server.Close()

			worker := newTestWorker(
				t,
				func(string) bool {
					return true
				},
			)

			result := worker.Process(
				context.Background(),
				frontier.CrawlTask{URL: server.URL},
			)

			if result.Status != StatusFailed {
				t.Fatal("expected failed status")
			}

			if result.BlockOrigin != tc.blockOrigin {
				t.Fatal("incorrect origin blocking")
			}

			if result.Downloaded {
				t.Fatal("failed response counted as download")
			}

			var statusErr *fetch.HTTPStatusError

			if !errors.As(result.Err, &statusErr) {
				t.Fatal("missing HTTP status error")
			}

			if statusErr.StatusCode != tc.status {
				t.Fatal("incorrect status code")
			}
		})
	}
}

func TestWorkerEmptyPage(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, "User-agent: *\nAllow: /\n")
				return
			}

			w.Header().Set("Content-Type", "text/html")

			fmt.Fprint(w, `
<html>
<body>
    <a href="/next"></a>
</body>
</html>
`)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	result := worker.Process(
		context.Background(),
		frontier.CrawlTask{URL: server.URL},
	)

	if result.Status != StatusEmpty {
		t.Fatalf(
			"expected empty status, got %d",
			result.Status,
		)
	}

	if result.Document != nil {
		t.Fatal("empty page produced a document")
	}

	if !result.Downloaded {
		t.Fatal("empty page should count as downloaded")
	}

	if len(result.Links) != 1 {
		t.Fatal("links from empty page were lost")
	}
}

func TestWorkerCancellation(t *testing.T) {
	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	result := worker.Process(
		ctx,
		frontier.CrawlTask{
			URL: "https://example.com",
		},
	)

	if result.Status != StatusCancelled {
		t.Fatal("expected cancelled result")
	}

	if !errors.Is(result.Err, context.Canceled) {
		t.Fatal("incorrect cancellation error")
	}
}

func TestWorkerPoolConcurrent(t *testing.T) {
	var active atomic.Int64
	var peak atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, "User-agent: *\nAllow: /\n")
				return
			}

			current := active.Add(1)
			defer active.Add(-1)

			for {
				old := peak.Load()

				if current <= old {
					break
				}

				if peak.CompareAndSwap(old, current) {
					break
				}
			}

			time.Sleep(20 * time.Millisecond)

			w.Header().Set("Content-Type", "text/html")

			fmt.Fprintf(
				w,
				"<html><body>Page %s</body></html>",
				r.URL.Path,
			)
		}),
	)

	defer server.Close()

	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	const workers = 4
	const tasks = 32

	pool, err := NewWorkerPool(
		ctx,
		worker,
		workers,
		8,
	)

	if err != nil {
		t.Fatal(err)
	}

	go func() {
		defer pool.CloseJobs()

		for i := 0; i < tasks; i++ {
			task := frontier.CrawlTask{
				URL: fmt.Sprintf(
					"%s/page/%d",
					server.URL,
					i,
				),
			}

			select {
			case pool.Jobs() <- task:
			case <-ctx.Done():
				return
			}
		}
	}()

	count := 0
	seen := make(map[string]struct{})

	for result := range pool.Results() {
		if result.Status != StatusSuccess {
			t.Errorf("worker failed: %v", result.Err)
			continue
		}

		if _, exists := seen[result.Task.URL]; exists {
			t.Error("duplicate worker result")
		}

		seen[result.Task.URL] = struct{}{}
		count++
	}

	if count != tasks {
		t.Fatalf(
			"expected %d results, got %d",
			tasks,
			count,
		)
	}

	if peak.Load() < 2 || peak.Load() > workers {
		t.Fatalf(
			"unexpected peak concurrency: %d",
			peak.Load(),
		)
	}

	t.Logf(
		"%d workers processed %d tasks, peak concurrency: %d",
		workers,
		count,
		peak.Load(),
	)
}

func TestWorkerPoolCompletion(t *testing.T) {
	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	pool, err := NewWorkerPool(
		ctx,
		worker,
		8,
		16,
	)

	if err != nil {
		t.Fatal(err)
	}

	pool.CloseJobs()

	pool.CloseJobs()

	select {
	case <-pool.Done():

	case <-time.After(3 * time.Second):
		t.Fatal("workers did not terminate")
	}

	if _, ok := <-pool.Results(); ok {
		t.Fatal("results channel was not closed")
	}
}

func TestWorkerPoolBackpressureCancellation(t *testing.T) {
	worker := newTestWorker(
		t,
		func(string) bool {
			return false
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	pool, err := NewWorkerPool(
		ctx,
		worker,
		4,
		0,
	)

	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 4; i++ {
		select {
		case pool.Jobs() <- frontier.CrawlTask{
			URL: "https://example.com",
		}:

		case <-time.After(3 * time.Second):
			t.Fatal("could not submit task")
		}
	}

	cancel()
	pool.CloseJobs()

	select {
	case <-pool.Done():

	case <-time.After(3 * time.Second):
		t.Fatal("workers blocked during cancellation")
	}
}

func TestWorkerPoolIdleCancellation(t *testing.T) {
	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	pool, err := NewWorkerPool(
		ctx,
		worker,
		32,
		64,
	)

	if err != nil {
		t.Fatal(err)
	}

	cancel()
	pool.CloseJobs()

	select {
	case <-pool.Done():

	case <-time.After(3 * time.Second):
		t.Fatal("idle workers failed to terminate")
	}
}

func TestWorkerPoolInvalidConfig(t *testing.T) {
	worker := newTestWorker(
		t,
		func(string) bool {
			return true
		},
	)

	ctx := context.Background()

	if _, err := NewWorkerPool(
		ctx, worker, 0, 10,
	); err == nil {
		t.Fatal("accepted zero workers")
	}

	if _, err := NewWorkerPool(
		ctx, worker, -1, 10,
	); err == nil {
		t.Fatal("accepted negative workers")
	}

	if _, err := NewWorkerPool(
		ctx, worker, 4, -1,
	); err == nil {
		t.Fatal("accepted negative queue size")
	}

	if _, err := NewWorkerPool(
		ctx, nil, 4, 10,
	); err == nil {
		t.Fatal("accepted nil worker")
	}
}
