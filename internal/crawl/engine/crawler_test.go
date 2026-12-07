package engine

import (
	"context"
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
	robotrules "search-engine/internal/crawl/robots"
)

func newTestCoordinator(
	t *testing.T,
	config Config,
) (*Crawler, *corpus.Storage, string) {
	t.Helper()

	path := filepath.Join(
		t.TempDir(),
		"documents.jsonl",
	)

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

	storage, err := corpus.NewStorage(path)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(fetcher.CloseIdleConnections)
	t.Cleanup(robots.CloseIdleConnections)

	t.Cleanup(func() {
		storage.Close()
	})

	engine, err := NewCrawler(
		config,
		fetcher,
		robots,
		storage,
	)

	if err != nil {
		t.Fatal(err)
	}

	return engine, storage, path
}

func runTestCoordinator(
	t *testing.T,
	engine *Crawler,
) CrawlStats {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	stats, err := engine.Run(ctx)

	if err != nil {
		t.Fatal(err)
	}

	return stats
}

func newTestCrawlSite(
	pages int,
) *httptest.Server {
	return httptest.NewServer(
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

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			if r.URL.Path == "/" {
				fmt.Fprint(
					w,
					"<html><body>Root document",
				)

				for i := 0; i < pages; i++ {
					fmt.Fprintf(
						w,
						`<a href="/page/%d">Page %d</a>`,
						i,
						i,
					)
				}

				fmt.Fprint(w, "</body></html>")
				return
			}

			fmt.Fprintf(
				w,
				"<html><body>Unique document %s</body></html>",
				r.URL.Path,
			)
		}),
	)
}

func TestCoordinatorDiscovery(t *testing.T) {
	server := newTestCrawlSite(20)

	defer server.Close()

	engine, storage, path := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      21,
			MaxDepth:      2,
			MaxAttempts:   100,
			MaxDiscovered: 100,
			Workers:       8,
			QueueSize:     16,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 21 {
		t.Fatalf(
			"expected 21 documents, got %d",
			stats.Stored,
		)
	}

	if stats.Discovered != 21 {
		t.Fatal("incorrect discovered count")
	}

	if stats.Attempted != 21 {
		t.Fatal("incorrect attempt count")
	}

	if storage.Count() != 21 {
		t.Fatal("incorrect storage count")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, 21)
}

func TestCoordinatorDocumentLimit(t *testing.T) {
	server := newTestCrawlSite(100)

	defer server.Close()

	engine, storage, path := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      10,
			MaxDepth:      2,
			MaxAttempts:   200,
			MaxDiscovered: 200,
			Workers:       32,
			QueueSize:     64,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 10 {
		t.Fatalf(
			"expected exactly 10 documents, got %d",
			stats.Stored,
		)
	}

	if stats.Attempted != 10 {
		t.Fatal("unnecessary attempts were scheduled")
	}

	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}

	validateStoredDocuments(t, path, 10)
}

func TestCoordinatorAttemptLimit(t *testing.T) {
	server := newTestCrawlSite(100)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      100,
			MaxDepth:      2,
			MaxAttempts:   7,
			MaxDiscovered: 200,
			Workers:       16,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Attempted != 7 {
		t.Fatalf(
			"expected 7 attempts, got %d",
			stats.Attempted,
		)
	}

	if stats.Stored != 7 {
		t.Fatal("incorrect stored document count")
	}
}

func TestCoordinatorDepthLimit(t *testing.T) {
	server := newTestCrawlSite(100)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      100,
			MaxDepth:      0,
			MaxAttempts:   200,
			MaxDiscovered: 200,
			Workers:       8,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 1 ||
		stats.Discovered != 1 ||
		stats.Attempted != 1 {

		t.Fatalf(
			"depth limit violated: %+v",
			stats,
		)
	}
}

func TestCoordinatorDiscoveryLimit(t *testing.T) {
	server := newTestCrawlSite(100)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      100,
			MaxDepth:      2,
			MaxAttempts:   200,
			MaxDiscovered: 5,
			Workers:       8,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Discovered != 5 {
		t.Fatal("discovery limit violated")
	}

	if stats.Stored != 5 {
		t.Fatal("incorrect stored count")
	}
}

func TestCoordinatorDuplicates(t *testing.T) {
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

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, `
<html><body>
Root document
<a href="/a">A</a>
<a href="/b">B</a>
<a href="/c">C</a>
</body></html>
`)

			case "/a", "/b":
				fmt.Fprint(
					w,
					"<html><body>Identical content</body></html>",
				)

			case "/c":
				fmt.Fprint(
					w,
					"<html><body>Different content</body></html>",
				)
			}
		}),
	)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      3,
			MaxDepth:      2,
			MaxAttempts:   10,
			MaxDiscovered: 20,
			Workers:       8,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 3 {
		t.Fatal("duplicate prevented target completion")
	}

	if stats.Duplicates != 1 {
		t.Fatal("incorrect duplicate count")
	}

	if stats.Attempted != 4 {
		t.Fatal("incorrect attempt count")
	}
}

func TestCoordinatorMultiOrigin(t *testing.T) {
	var active atomic.Int64
	var peak atomic.Int64

	makeSite := func(name string) *httptest.Server {
		return httptest.NewServer(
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

				time.Sleep(75 * time.Millisecond)

				w.Header().Set(
					"Content-Type",
					"text/html",
				)

				fmt.Fprintf(
					w,
					"<html><body>Document %s</body></html>",
					name,
				)
			}),
		)
	}

	a := makeSite("A")
	b := makeSite("B")
	c := makeSite("C")

	defer a.Close()
	defer b.Close()
	defer c.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds: []string{
				a.URL,
				b.URL,
				c.URL,
			},
			MaxPages:      3,
			MaxDepth:      0,
			MaxAttempts:   10,
			MaxDiscovered: 10,
			Workers:       3,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 3 {
		t.Fatal("incorrect document count")
	}

	if peak.Load() < 2 || peak.Load() > 3 {
		t.Fatalf(
			"unexpected peak concurrency: %d",
			peak.Load(),
		)
	}

	t.Logf(
		"Peak multi-origin concurrency: %d",
		peak.Load(),
	)
}

func TestCoordinatorSameOrigin(t *testing.T) {
	var active atomic.Int64
	var peak atomic.Int64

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

			time.Sleep(10 * time.Millisecond)

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			fmt.Fprintf(
				w,
				"<html><body>Document %s</body></html>",
				r.URL.Path,
			)
		}),
	)

	defer server.Close()

	var seeds []string

	for i := 0; i < 20; i++ {
		seeds = append(
			seeds,
			fmt.Sprintf("%s/%d", server.URL, i),
		)
	}

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         seeds,
			MaxPages:      20,
			MaxDepth:      0,
			MaxAttempts:   30,
			MaxDiscovered: 30,
			Workers:       16,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 20 {
		t.Fatal("incorrect document count")
	}

	if peak.Load() != 1 {
		t.Fatalf(
			"same-origin concurrency exceeded one: %d",
			peak.Load(),
		)
	}
}

func TestCoordinatorOriginBlocking(t *testing.T) {
	var pageRequests atomic.Int64
	var robotsRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				robotsRequests.Add(1)

				w.WriteHeader(
					http.StatusServiceUnavailable,
				)

				return
			}

			pageRequests.Add(1)

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			fmt.Fprint(
				w,
				"<html><body>Document</body></html>",
			)
		}),
	)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds: []string{
				server.URL + "/a",
				server.URL + "/b",
				server.URL + "/c",
			},
			MaxPages:      10,
			MaxDepth:      0,
			MaxAttempts:   10,
			MaxDiscovered: 10,
			Workers:       8,
		},
	)

	stats := runTestCoordinator(t, engine)

	if robotsRequests.Load() != 1 {
		t.Fatalf(
			"expected one robots request, got %d",
			robotsRequests.Load(),
		)
	}

	if pageRequests.Load() != 0 {
		t.Fatal(
			"blocked origin received page requests",
		)
	}

	if stats.Attempted != 3 ||
		stats.Blocked != 3 ||
		stats.Failed != 0 ||
		stats.Retried != 0 ||
		stats.Stored != 0 {

		t.Fatalf(
			"incorrect origin blocking statistics: %+v",
			stats,
		)
	}
}

func TestCoordinatorCancellation(t *testing.T) {
	started := make(chan struct{})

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

			close(started)

			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}),
	)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      10,
			MaxDepth:      2,
			MaxAttempts:   20,
			MaxDiscovered: 20,
			Workers:       8,
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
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
		t.Fatal("request did not start")
	}

	select {
	case result := <-done:
		if !errors.Is(
			result.err,
			context.Canceled,
		) {
			t.Fatalf(
				"expected cancellation, got %v",
				result.err,
			)
		}

		if result.stats.FinishedAt.IsZero() {
			t.Fatal("missing final timestamp")
		}
		if result.stats.Cancelled != 1 || result.stats.Attempted != 1 || result.stats.Failed != 0 {
			t.Fatalf("incorrect cancellation accounting: %+v", result.stats)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("crawler failed to terminate")
	}
}

func TestCoordinatorNaturalTermination(t *testing.T) {
	server := newTestCrawlSite(5)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      1000,
			MaxDepth:      5,
			MaxAttempts:   2000,
			MaxDiscovered: 2000,
			Workers:       32,
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 6 {
		t.Fatal("incorrect document count")
	}

	if stats.Attempted != 6 {
		t.Fatal("incorrect attempt count")
	}

	if stats.FinishedAt.IsZero() {
		t.Fatal("crawl was not finalized")
	}
}

func TestCoordinatorRepeatedRun(t *testing.T) {
	server := newTestCrawlSite(0)

	defer server.Close()

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:         []string{server.URL},
			MaxPages:      1,
			MaxDepth:      0,
			MaxAttempts:   10,
			MaxDiscovered: 10,
			Workers:       2,
		},
	)

	runTestCoordinator(t, engine)

	if _, err := engine.Run(
		context.Background(),
	); err == nil {
		t.Fatal("crawler accepted a second run")
	}
}

func TestCoordinatorProgress(t *testing.T) {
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

			time.Sleep(100 * time.Millisecond)

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			fmt.Fprint(
				w,
				"<html><body>Test document</body></html>",
			)
		}),
	)

	defer server.Close()

	var reports atomic.Int64

	engine, _, _ := newTestCoordinator(
		t,
		Config{
			Seeds:            []string{server.URL},
			MaxPages:         1,
			MaxDepth:         0,
			MaxAttempts:      10,
			MaxDiscovered:    10,
			Workers:          4,
			ProgressInterval: 10 * time.Millisecond,

			OnProgress: func(stats CrawlStats) {
				reports.Add(1)
			},
		},
	)

	stats := runTestCoordinator(t, engine)

	if stats.Stored != 1 {
		t.Fatal("incorrect stored count")
	}

	if reports.Load() == 0 {
		t.Fatal("no progress reports generated")
	}

	t.Logf(
		"Generated %d progress reports",
		reports.Load(),
	)
}
