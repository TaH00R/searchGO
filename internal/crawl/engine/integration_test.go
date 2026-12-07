package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corpus "search-engine/internal/corpus"
	"search-engine/internal/crawl/frontier"
)

func integrationConfig(
	seeds []string,
	limit int,
) Config {
	return Config{
		Seeds:         seeds,
		MaxPages:      limit,
		MaxDepth:      10,
		MaxAttempts:   10000,
		MaxDiscovered: 10000,
		Workers:       8,
		QueueSize:     16,
	}
}

func integrationHTML(
	w http.ResponseWriter,
	body string,
) {
	w.Header().Set("Content-Type", "text/html")

	fmt.Fprintf(
		w,
		"<html><body>%s</body></html>",
		body,
	)
}

func integrationRobots(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain")

	fmt.Fprint(
		w,
		"User-agent: *\nAllow: /\n",
	)
}

func assertIntegrationAccounting(
	t *testing.T,
	stats CrawlStats,
) {
	t.Helper()

	accounted := stats.Stored +
		stats.Duplicates +
		stats.Blocked +
		stats.Failed +
		stats.EmptyPages +
		stats.Cancelled +
		stats.Retried + stats.Redirected

	if accounted != stats.Attempted {
		t.Fatalf(
			"attempt accounting mismatch: "+
				"attempted=%d accounted=%d stats=%+v",
			stats.Attempted,
			accounted,
			stats,
		)
	}

	if stats.Downloaded > stats.Attempted {
		t.Fatal("downloads exceed attempted tasks")
	}

	if stats.Stored > stats.Downloaded {
		t.Fatal("stored documents exceed downloads")
	}

	if stats.Attempted > stats.Discovered+stats.Retried {
		t.Fatal("attempts exceed discovery and retries")
	}

	if stats.RetryExhausted > stats.Failed {
		t.Fatal("exhausted retries exceed failures")
	}

	if stats.StartedAt.IsZero() ||
		stats.FinishedAt.IsZero() {

		t.Fatal("missing crawl timestamps")
	}

	if stats.FinishedAt.Before(stats.StartedAt) {
		t.Fatal("invalid crawl timestamps")
	}
}

func assertIntegrationOutput(
	t *testing.T,
	storage *corpus.Storage,
	path string,
	expected int,
) {
	t.Helper()

	if storage.Count() != uint64(expected) {
		t.Fatalf(
			"expected %d stored documents, got %d",
			expected,
			storage.Count(),
		)
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, expected)
}

func TestIntegrationCyclicGraph(t *testing.T) {
	pages := map[string]string{
		"/": `Root document
			<a href="/a">A</a>
			<a href="/b">B</a>
			<a href="/a">Duplicate A</a>`,

		"/a": `Document A
			<a href="/a">Self</a>
			<a href="/b">B</a>
			<a href="/c">C</a>`,

		"/b": `Document B
			<a href="/a">A</a>
			<a href="/c">C</a>`,

		"/c": `Document C
			<a href="/">Root</a>`,
	}

	var mu sync.Mutex
	requests := make(map[string]int)

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			mu.Lock()
			requests[r.URL.Path]++
			mu.Unlock()

			body, exists := pages[r.URL.Path]

			if !exists {
				http.NotFound(w, r)
				return
			}

			integrationHTML(w, body)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if stats.Discovered != 4 ||
		stats.Attempted != 4 ||
		stats.Stored != 4 {

		t.Fatalf("incorrect cycle handling: %+v", stats)
	}

	mu.Lock()

	for page := range pages {
		if requests[page] != 1 {
			t.Errorf(
				"%s fetched %d times",
				page,
				requests[page],
			)
		}
	}

	mu.Unlock()

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 4)
}

func TestIntegrationDuplicateHeavy(t *testing.T) {
	const total = 100
	const unique = 10

	var pageRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			id, err := strconv.Atoi(
				strings.TrimPrefix(r.URL.Path, "/page/"),
			)

			if err != nil || id < 0 || id >= total {
				http.NotFound(w, r)
				return
			}

			pageRequests.Add(1)

			integrationHTML(
				w,
				fmt.Sprintf("Content group %d", id%unique),
			)
		}),
	)

	defer server.Close()

	seeds := make([]string, 0, total)

	for i := 0; i < total; i++ {
		seeds = append(
			seeds,
			fmt.Sprintf("%s/page/%d", server.URL, i),
		)
	}

	config := integrationConfig(seeds, total)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if stats.Attempted != total {
		t.Fatal("incorrect attempt count")
	}

	if stats.Downloaded != total {
		t.Fatal("incorrect download count")
	}

	if stats.Stored != unique {
		t.Fatalf(
			"expected %d unique documents, got %d",
			unique,
			stats.Stored,
		)
	}

	if stats.Duplicates != total-unique {
		t.Fatalf(
			"expected %d duplicates, got %d",
			total-unique,
			stats.Duplicates,
		)
	}

	if pageRequests.Load() != total {
		t.Fatal("incorrect HTTP request count")
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, unique)

	t.Logf(
		"Downloaded %d pages, stored %d, rejected %d duplicates",
		stats.Downloaded,
		stats.Stored,
		stats.Duplicates,
	)
}

func TestIntegrationCrossOriginScope(t *testing.T) {
	var externalRequests atomic.Int64

	external := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			externalRequests.Add(1)

			integrationHTML(w, "External document")
		}),
	)

	defer external.Close()

	allowed := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			if r.URL.Path == "/" {
				integrationHTML(
					w,
					fmt.Sprintf(
						`Root document
						<a href="/internal">Internal</a>
						<a href="%s">External</a>`,
						external.URL,
					),
				)

				return
			}

			integrationHTML(w, "Internal document")
		}),
	)

	defer allowed.Close()

	config := integrationConfig(
		[]string{allowed.URL},
		100,
	)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if externalRequests.Load() != 0 {
		t.Fatal("crawler accessed an external origin")
	}

	if stats.Discovered != 2 ||
		stats.Attempted != 2 ||
		stats.Downloaded != 2 ||
		stats.Stored != 2 ||
		stats.Failed != 0 ||
		stats.Blocked != 0 ||
		stats.Retried != 0 {

		t.Fatalf("scope enforcement failed: %+v", stats)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 2)
}

func TestIntegrationMixedResponses(t *testing.T) {
	var privateRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				fmt.Fprint(w, `
User-agent: *
Disallow: /private
`)

			case "/valid":
				integrationHTML(w, "Valid article")

			case "/missing":
				http.NotFound(w, r)

			case "/error":
				w.WriteHeader(
					http.StatusInternalServerError,
				)

			case "/json":
				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				fmt.Fprint(w, `{"data":123}`)

			case "/empty":
				integrationHTML(
					w,
					`<a href="/child"></a>`,
				)

			case "/child":
				integrationHTML(
					w,
					"Discovered child document",
				)

			case "/private":
				privateRequests.Add(1)

				integrationHTML(w, "Private document")

			default:
				http.NotFound(w, r)
			}
		}),
	)

	defer server.Close()

	seeds := []string{
		server.URL + "/valid",
		server.URL + "/missing",
		server.URL + "/error",
		server.URL + "/json",
		server.URL + "/empty",
		server.URL + "/private",
	}

	config := integrationConfig(seeds, 100)

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if stats.Discovered != 7 ||
		stats.Attempted != 10 ||
		stats.Downloaded != 3 ||
		stats.Stored != 2 ||
		stats.Failed != 3 ||
		stats.Blocked != 1 ||
		stats.EmptyPages != 1 ||
		stats.Retried != 3 ||
		stats.RetryExhausted != 1 ||
		stats.Duplicates != 0 ||
		stats.Cancelled != 0 {

		t.Fatalf("unexpected mixed results: %+v", stats)
	}

	if privateRequests.Load() != 0 {
		t.Fatal("robots restriction was violated")
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 2)
}

func TestIntegrationGracefulShutdown(t *testing.T) {
	started := make(chan struct{})
	requestCancelled := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				integrationRobots(w)

			case "/":
				integrationHTML(
					w,
					`Initial document
					<a href="/slow">Slow page</a>`,
				)

			case "/slow":
				close(started)

				select {
				case <-r.Context().Done():
					close(requestCancelled)

				case <-time.After(5 * time.Second):
				}

			default:
				http.NotFound(w, r)
			}
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	type outcome struct {
		stats CrawlStats
		err   error
	}

	done := make(chan outcome, 1)

	go func() {
		stats, err := engine.Run(ctx)

		done <- outcome{
			stats: stats,
			err:   err,
		}
	}()

	select {
	case <-started:
		cancel()

	case <-time.After(3 * time.Second):
		t.Fatal("slow request did not start")
	}

	select {
	case result := <-done:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf(
				"expected context cancellation, got %v",
				result.err,
			)
		}

		if result.stats.Stored != 1 {
			t.Fatal("previously stored document was lost")
		}

		if result.stats.Cancelled != 1 {
			t.Fatalf(
				"expected 1 cancelled task, got %d",
				result.stats.Cancelled,
			)
		}

		assertIntegrationAccounting(t, result.stats)

	case <-time.After(3 * time.Second):
		t.Fatal("crawler failed to shut down")
	}

	select {
	case <-requestCancelled:

	case <-time.After(3 * time.Second):
		t.Fatal("HTTP request was not cancelled")
	}

	validateStoredDocuments(t, path, 1)

	assertIntegrationOutput(t, storage, path, 1)
}

func TestIntegrationCancelledResultDelivery(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	worker := newTestWorker(
		t,
		func(string) bool {
			close(entered)
			<-release
			return false
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	var releaseOnce sync.Once

	unblock := func() {
		releaseOnce.Do(func() {
			close(release)
		})
	}

	defer unblock()

	pool, err := NewWorkerPool(ctx, worker, 1, 1)

	if err != nil {
		t.Fatal(err)
	}

	defer pool.CloseJobs()

	select {
	case pool.Jobs() <- frontier.CrawlTask{
		URL: "https://example.com/",
	}:

	case <-time.After(3 * time.Second):
		t.Fatal("job submission failed")
	}

	select {
	case <-entered:

	case <-time.After(3 * time.Second):
		t.Fatal("worker did not enter processing")
	}

	cancel()
	unblock()
	pool.CloseJobs()

	select {
	case <-pool.Done():

	case <-time.After(3 * time.Second):
		t.Fatal("worker did not terminate")
	}

	result, ok := <-pool.Results()

	if !ok {
		t.Fatal("completed result was discarded")
	}

	if result.Status != StatusBlocked {
		t.Fatalf(
			"unexpected result status: %d",
			result.Status,
		)
	}

	if _, ok := <-pool.Results(); ok {
		t.Fatal("unexpected additional result")
	}
}

func TestIntegrationPreCancelled(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)

			integrationHTML(w, "Unexpected request")
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	stats, err := engine.Run(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected cancellation, got %v",
			err,
		)
	}

	if requests.Load() != 0 {
		t.Fatal("cancelled crawl issued HTTP requests")
	}

	if stats.Attempted != 0 {
		t.Fatal("cancelled crawl scheduled work")
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 0)
}

func TestIntegrationStorageFailure(t *testing.T) {
	server := newTestCrawlSite(20)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	engine, storage, _ := newTestCoordinator(
		t,
		config,
	)

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	stats, err := engine.Run(ctx)

	if !errors.Is(err, corpus.ErrStorageClosed) {
		t.Fatalf(
			"expected storage failure, got %v",
			err,
		)
	}

	if stats.Stored != 0 {
		t.Fatal("document counted as stored after failure")
	}

	if stats.Attempted != 1 {
		t.Fatal("crawler continued scheduling after failure")
	}

	if stats.FinishedAt.IsZero() {
		t.Fatal("failed crawl was not finalized")
	}
}

func newIntegrationSite(
	siteID int,
	pages int,
	requests *atomic.Int64,
) *httptest.Server {
	return httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			requests.Add(1)

			if r.URL.Path == "/" {
				var body strings.Builder

				fmt.Fprintf(
					&body,
					"Root document of site %d ",
					siteID,
				)

				for i := 1; i < pages; i++ {
					fmt.Fprintf(
						&body,
						`<a href="/page/%d">Article %d</a> `,
						i,
						i,
					)
				}

				integrationHTML(w, body.String())
				return
			}

			id, err := strconv.Atoi(
				strings.TrimPrefix(r.URL.Path, "/page/"),
			)

			if err != nil || id < 1 || id >= pages {
				http.NotFound(w, r)
				return
			}

			integrationHTML(
				w,
				fmt.Sprintf(
					"Site %d unique article %d. "+
						"Search engine integration test content.",
					siteID,
					id,
				),
			)
		}),
	)
}

func TestIntegrationLargeScale(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping large-scale integration test")
	}

	const origins = 8
	const pagesPerOrigin = 128
	const total = origins * pagesPerOrigin

	var requests atomic.Int64

	seeds := make([]string, 0, origins)

	for i := 0; i < origins; i++ {
		server := newIntegrationSite(
			i,
			pagesPerOrigin,
			&requests,
		)

		t.Cleanup(server.Close)

		seeds = append(seeds, server.URL)
	}

	config := integrationConfig(seeds, total)

	config.Workers = 8
	config.QueueSize = 16
	config.MaxDepth = 1
	config.MaxAttempts = total
	config.MaxDiscovered = total

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)

	defer cancel()

	stats, err := engine.Run(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if stats.Discovered != total ||
		stats.Attempted != total ||
		stats.Downloaded != total ||
		stats.Stored != total {

		t.Fatalf("large-scale crawl incomplete: %+v", stats)
	}

	if stats.Duplicates != 0 ||
		stats.Blocked != 0 ||
		stats.Failed != 0 ||
		stats.EmptyPages != 0 ||
		stats.Cancelled != 0 {

		t.Fatalf("unexpected crawl outcomes: %+v", stats)
	}

	if requests.Load() != total {
		t.Fatalf(
			"expected %d HTTP page requests, got %d",
			total,
			requests.Load(),
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, total)

	t.Logf(
		"Crawled %d documents across %d origins",
		stats.Stored,
		origins,
	)

	t.Logf(
		"Duration: %s",
		stats.Duration(),
	)

	t.Logf(
		"Throughput: %.2f pages/sec",
		stats.PagesPerSecond(),
	)

	t.Logf(
		"Downloaded bytes: %d",
		stats.Bytes,
	)
}

func TestIntegrationRepeatedLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping repeated lifecycle test")
	}

	const iterations = 10
	const documents = 21

	server := newTestCrawlSite(documents - 1)

	defer server.Close()

	for i := 0; i < iterations; i++ {
		t.Run(fmt.Sprintf("run_%d", i), func(t *testing.T) {
			config := integrationConfig(
				[]string{server.URL},
				documents,
			)

			config.Workers = 16

			engine, storage, path := newTestCoordinator(
				t,
				config,
			)

			stats := runTestCoordinator(t, engine)

			if stats.Stored != documents {
				t.Fatal("incomplete crawl")
			}

			assertIntegrationAccounting(t, stats)

			assertIntegrationOutput(
				t,
				storage,
				path,
				documents,
			)
		})
	}

	t.Logf(
		"Completed %d independent crawler lifecycles",
		iterations,
	)
}

func validateStoredDocuments(
	t *testing.T,
	path string,
	expected int,
) {
	t.Helper()

	file, err := os.Open(path)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	decoder := json.NewDecoder(file)

	count := 0
	hashes := make(map[string]struct{})

	for {
		var doc corpus.Document

		err := decoder.Decode(&doc)

		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatalf("invalid JSONL: %v", err)
		}

		count++

		if doc.ID != uint64(count) {
			t.Fatalf(
				"expected ID %d, got %d",
				count,
				doc.ID,
			)
		}

		if doc.ContentHash != corpus.ContentHash(doc.Text) {
			t.Fatal("incorrect content hash")
		}

		if _, exists := hashes[doc.ContentHash]; exists {
			t.Fatal("duplicate content in output")
		}

		hashes[doc.ContentHash] = struct{}{}
	}

	if count != expected {
		t.Fatalf(
			"expected %d documents, got %d",
			expected,
			count,
		)
	}
}
