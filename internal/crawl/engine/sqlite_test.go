package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	corpus "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	frontierdb "search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
)

func newSQLiteCrawlerFrontier(
	t *testing.T,
	capacity int,
) (*frontierdb.SQLiteFrontier, *sql.DB) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "crawl.db")
	frontier, err := frontierdb.NewSQLiteFrontier(
		context.Background(),
		path,
		capacity,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := frontier.Close(); err != nil {
			t.Error(err)
		}
	})

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return frontier, db
}

func countSQLiteTaskState(
	t *testing.T,
	db *sql.DB,
	state frontierdb.TaskState,
) int {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		context.Background(),
		`
		SELECT COUNT(*)
		FROM crawl_tasks
		WHERE state = ?
		`,
		string(state),
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	return count
}

func TestIntegrationSQLiteCrawler(t *testing.T) {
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
					`<html><body>
						Root document
						<a href="/a">A</a>
						<a href="/b">B</a>
						<a href="/c">C</a>
					</body></html>`,
				)

			case "/a", "/b", "/c":
				integrationHTML(
					w,
					"Unique document "+r.URL.Path,
				)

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

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(
		t,
		engine,
	)

	if stats.Stored != 4 ||
		stats.Discovered != 4 ||
		stats.Attempted != 4 {

		t.Fatalf(
			"incorrect crawl statistics: %+v",
			stats,
		)
	}

	completed := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	)

	if completed != 4 {
		t.Fatalf(
			"expected four completed tasks, got %d",
			completed,
		)
	}

	inProgress := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskInProgress,
	)

	if inProgress != 0 {
		t.Fatal("outstanding claims remain")
	}

	empty, err := frontier.Empty(
		context.Background(),
	)

	if err != nil || !empty {
		t.Fatal(
			"persistent frontier should be empty",
			err,
		)
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		4,
	)
}

func TestIntegrationSQLiteCrawlerRetry(t *testing.T) {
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

			integrationHTML(
				w,
				"Successfully retried document",
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(
		t,
		engine,
	)

	if requests.Load() != 3 {
		t.Fatalf(
			"expected three requests, got %d",
			requests.Load(),
		)
	}

	if stats.Stored != 1 ||
		stats.Attempted != 3 ||
		stats.Retried != 2 ||
		stats.Failed != 0 ||
		stats.RetryExhausted != 0 {

		t.Fatalf(
			"incorrect retry statistics: %+v",
			stats,
		)
	}

	var state string
	var retries int
	var retryAt int64

	err := db.QueryRowContext(
		context.Background(),
		`
		SELECT state, retries, retry_at
		FROM crawl_tasks
		WHERE url = ?
		`,
		server.URL+"/",
	).Scan(
		&state,
		&retries,
		&retryAt,
	)

	if err != nil {
		t.Fatal(err)
	}

	if state != string(frontierdb.TaskCompleted) ||
		retries != 2 ||
		retryAt != 0 {

		t.Fatalf(
			"incorrect persisted retry state: %s %d %d",
			state,
			retries,
			retryAt,
		)
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		1,
	)
}

func TestIntegrationSQLiteCrawlerDocumentLimit(
	t *testing.T,
) {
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
					`<html><body>
						Root document
						<a href="/a">A</a>
						<a href="/b">B</a>
						<a href="/c">C</a>
					</body></html>`,
				)

			default:
				integrationHTML(
					w,
					"Unique document "+r.URL.Path,
				)
			}
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		2,
	)

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(
		t,
		engine,
	)

	if stats.Stored != 2 ||
		stats.Discovered != 4 ||
		stats.Attempted != 2 {

		t.Fatalf(
			"incorrect document limit statistics: %+v",
			stats,
		)
	}

	completed := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	)

	pending := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskPending,
	)

	inProgress := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskInProgress,
	)

	if completed != 2 ||
		pending != 2 ||
		inProgress != 0 {

		t.Fatalf(
			"incorrect persistent states: completed=%d pending=%d in_progress=%d",
			completed,
			pending,
			inProgress,
		)
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		2,
	)
}

func TestIntegrationSQLiteCrawlerCancellation(
	t *testing.T,
) {
	started := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)

				return
			}

			close(started)

			<-r.Context().Done()
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	done := make(chan struct{})

	var stats CrawlStats
	var runErr error

	go func() {
		defer close(done)

		stats, runErr = engine.Run(ctx)
	}()

	select {
	case <-started:
		cancel()

	case <-time.After(5 * time.Second):
		cancel()

		<-done

		t.Fatal("document request did not start")
	}

	select {
	case <-done:

	case <-time.After(15 * time.Second):
		t.Fatal("crawler did not shut down")
	}

	if !errors.Is(runErr, context.Canceled) {
		t.Fatalf(
			"expected context cancellation, got %v",
			runErr,
		)
	}

	if stats.Stored != 0 ||
		stats.Attempted != 1 ||
		stats.Cancelled != 1 {

		t.Fatalf(
			"incorrect cancellation statistics: %+v",
			stats,
		)
	}

	inProgress := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskInProgress,
	)

	pending := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskPending,
	)

	if inProgress != 0 || pending != 1 {
		t.Fatalf(
			"interrupted task not released: pending=%d in_progress=%d",
			pending,
			inProgress,
		)
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		0,
	)
}

func TestIntegrationSQLiteCrawlerSitemap(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				fmt.Fprintf(
					w,
					"User-agent: *\nAllow: /\nSitemap: http://%s/sitemap.xml\n",
					r.Host,
				)

			case "/sitemap.xml":
				fmt.Fprintf(
					w,
					`<urlset>
						<url><loc>http://%s/a</loc></url>
						<url><loc>http://%s/b</loc></url>
						<url><loc>http://%s/c</loc></url>
					</urlset>`,
					r.Host,
					r.Host,
					r.Host,
				)

			default:
				integrationHTML(
					w,
					"Unique document "+r.URL.Path,
				)
			}
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	config.EnableSitemaps = true

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(
		t,
		engine,
	)

	if stats.Stored != 4 ||
		stats.Discovered != 4 ||
		stats.Attempted != 4 ||
		stats.SitemapsFetched != 1 ||
		stats.SitemapURLsAdded != 3 {

		t.Fatalf(
			"incorrect sitemap statistics: %+v",
			stats,
		)
	}

	completed := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	)

	if completed != 4 {
		t.Fatal("sitemap tasks were not completed")
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		4,
	)
}

func TestIntegrationSQLiteCrawlerTerminalStates(
	t *testing.T,
) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				fmt.Fprint(
					w,
					"User-agent: *\nDisallow: /private\n",
				)

			case "/":
				integrationHTML(
					w,
					`<html><body>
						Root document
						<a href="/missing">Missing</a>
						<a href="/private">Private</a>
					</body></html>`,
				)

			case "/missing":
				http.NotFound(w, r)

			case "/private":
				t.Error("robots-blocked page was requested")

				http.Error(
					w,
					"unexpected request",
					http.StatusInternalServerError,
				)
			}
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	frontier, db := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	config.Frontier = frontier

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(
		t,
		engine,
	)

	if stats.Stored != 1 ||
		stats.Failed != 1 ||
		stats.Blocked != 1 ||
		stats.Attempted != 3 {

		t.Fatalf(
			"incorrect terminal statistics: %+v",
			stats,
		)
	}

	completed := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskCompleted,
	)

	failed := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskFailed,
	)

	blocked := countSQLiteTaskState(
		t,
		db,
		frontierdb.TaskBlocked,
	)

	if completed != 1 ||
		failed != 1 ||
		blocked != 1 {

		t.Fatalf(
			"incorrect database states: completed=%d failed=%d blocked=%d",
			completed,
			failed,
			blocked,
		)
	}

	assertIntegrationAccounting(t, stats)

	assertIntegrationOutput(
		t,
		storage,
		path,
		1,
	)
}

func TestIntegrationSQLiteCrawlerRejectResume(
	t *testing.T,
) {
	ctx := context.Background()

	config := integrationConfig(
		[]string{"https://example.com/"},
		100,
	)

	frontier, _ := newSQLiteCrawlerFrontier(
		t,
		config.MaxDiscovered,
	)

	inserted, err := frontier.Push(
		ctx,
		frontierdb.CrawlTask{
			URL:    "https://example.com/",
			Origin: "https://example.com",
		},
	)

	if err != nil || !inserted {
		t.Fatal(
			"unable to initialize existing frontier",
			err,
		)
	}

	config.Frontier = frontier

	fetcher := fetch.NewFetcher(
		5*time.Second,
		"TestBot/1.0",
		1024*1024,
	)

	defer fetcher.CloseIdleConnections()

	robots := robotrules.NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer robots.CloseIdleConnections()

	storage, err := corpus.NewStorage(
		filepath.Join(
			t.TempDir(),
			"documents.jsonl",
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	defer storage.Close()

	_, err = NewCrawler(
		config,
		fetcher,
		robots,
		storage,
	)

	if err == nil {
		t.Fatal("unsafe frontier resume was accepted")
	}

	discovered, err := frontier.Discovered(ctx)

	if err != nil || discovered != 1 {
		t.Fatal(
			"existing frontier was modified",
			err,
		)
	}
}

func TestBulkDiscoveryAcrossChunks(t *testing.T) {
	ctx := context.Background()

	frontier, _ := newSQLiteCrawlerFrontier(t, 1000)

	origin := "https://example.com"

	engine := &Crawler{
		config: Config{
			MaxDepth:               3,
			MaxDiscovered:          1000,
			MaxDiscoveredPerOrigin: 300,
		},
		frontier: frontier,

		allowedOrigins: map[string]struct{}{
			origin: {},
		},

		blockedOrigins:   make(map[string]struct{}),
		originDiscovered: make(map[string]int),
		trapPolicy:       DefaultTrapPolicy(),
	}

	links := make([]string, 0, 1200)

	for i := 0; i < 600; i++ {
		links = append(links, fmt.Sprintf(
			"%s/page/%d",
			origin,
			i,
		))
	}

	links = append(links, links...)

	stats := NewAtomicCrawlStats()

	if err := engine.discoverLinks(
		ctx,
		links,
		1,
		stats,
	); err != nil {
		t.Fatal(err)
	}

	count, err := frontier.Discovered(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if count != 300 {
		t.Fatalf(
			"expected 300 discovered URLs, got %d",
			count,
		)
	}

	if engine.originDiscovered[origin] != 300 {
		t.Fatal("origin accounting inconsistent")
	}

	if err := engine.discoverLinks(
		ctx,
		links,
		1,
		stats,
	); err != nil {
		t.Fatal(err)
	}

	count, err = frontier.Discovered(ctx)

	if err != nil || count != 300 {
		t.Fatal("repeated discovery changed count", err)
	}
}
