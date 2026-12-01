package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Verify that sitemap documents can be discovered
// without requiring any HTML hyperlinks.
func TestIntegrationSitemapDiscovery(t *testing.T) {
	var robotsRequests atomic.Int64
	var sitemapRequests atomic.Int64
	var pageRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				robotsRequests.Add(1)

				fmt.Fprintf(w, `
User-agent: *
Allow: /
Sitemap: http://%s/articles.xml
`, r.Host)

			case "/articles.xml":
				sitemapRequests.Add(1)

				fmt.Fprintf(w, `
<urlset>
    <url><loc>http://%s/a</loc></url>
    <url><loc>http://%s/b</loc></url>
    <url><loc>http://%s/c</loc></url>
</urlset>`, r.Host, r.Host, r.Host)

			case "/", "/a", "/b", "/c":
				pageRequests.Add(1)

				integrationHTML(
					w,
					"Document "+r.URL.Path,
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

	config.EnableSitemaps = true

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if robotsRequests.Load() != 1 ||
		sitemapRequests.Load() != 1 ||
		pageRequests.Load() != 4 {

		t.Fatalf(
			"incorrect requests: robots=%d sitemap=%d pages=%d",
			robotsRequests.Load(),
			sitemapRequests.Load(),
			pageRequests.Load(),
		)
	}

	if stats.Discovered != 4 ||
		stats.Attempted != 4 ||
		stats.Stored != 4 ||
		stats.SitemapsFetched != 1 ||
		stats.SitemapURLsAdded != 3 {

		t.Fatalf(
			"incorrect sitemap statistics: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 4)
}

// Verify fallback sitemap discovery and enforcement
// of per-origin discovery limits.
func TestIntegrationSitemapBudget(t *testing.T) {
	var pageRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				integrationRobots(w)

			case "/sitemap.xml":
				fmt.Fprint(w, "<urlset>")

				for i := 0; i < 100; i++ {
					fmt.Fprintf(
						w,
						"<url><loc>http://%s/page/%d</loc></url>",
						r.Host,
						i,
					)
				}

				fmt.Fprint(w, "</urlset>")

			default:
				pageRequests.Add(1)

				integrationHTML(
					w,
					"Document "+r.URL.Path,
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
	config.MaxDiscoveredPerOrigin = 10

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if pageRequests.Load() != 10 {
		t.Fatal("origin discovery budget exceeded")
	}

	if stats.Stored != 10 ||
		stats.Discovered != 10 ||
		stats.SitemapsFetched != 1 ||
		stats.SitemapURLsAdded != 9 {

		t.Fatalf(
			"incorrect budget statistics: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 10)
}

// Verify that an exhausted sitemap request still
// applies its Retry-After cooldown to page requests.
func TestIntegrationSitemapCooldown(t *testing.T) {
	var cooldownStart atomic.Int64
	var pageTime atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				integrationRobots(w)

			case "/sitemap.xml":
				cooldownStart.Store(
					time.Now().UnixNano(),
				)

				w.Header().Set("Retry-After", "1")

				w.WriteHeader(
					http.StatusServiceUnavailable,
				)

			default:
				pageTime.Store(
					time.Now().UnixNano(),
				)

				integrationHTML(
					w,
					"Valid root document",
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

	config.RetryPolicy = &RetryPolicy{
		MaxRetries: 0,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if cooldownStart.Load() == 0 ||
		pageTime.Load() == 0 {

		t.Fatal("expected sitemap and page requests")
	}

	elapsed := time.Duration(
		pageTime.Load() - cooldownStart.Load(),
	)

	if elapsed < time.Second {
		t.Fatalf(
			"origin cooldown violated: %s",
			elapsed,
		)
	}

	if stats.Stored != 1 ||
		stats.SitemapsFailed != 1 {

		t.Fatalf(
			"incorrect cooldown result: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 1)

	t.Logf("Observed origin cooldown: %s", elapsed)
}

// Verify that cancelling sitemap discovery prevents
// the normal document crawler from starting.
func TestIntegrationSitemapCancellation(t *testing.T) {
	var pageRequests atomic.Int64

	started := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/robots.txt":
				integrationRobots(w)

			case "/sitemap.xml":
				close(started)

				<-r.Context().Done()

			default:
				pageRequests.Add(1)

				integrationHTML(w, "Unexpected page")
			}
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	config.EnableSitemaps = true

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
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

	case <-time.After(3 * time.Second):
		t.Fatal("sitemap request did not start")
	}

	select {
	case <-done:

	case <-time.After(3 * time.Second):
		t.Fatal("crawler did not shut down")
	}

	if runErr == nil {
		t.Fatal("expected cancellation error")
	}

	if pageRequests.Load() != 0 ||
		stats.Attempted != 0 ||
		stats.Stored != 0 {

		t.Fatalf(
			"crawler continued after cancellation: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 0)
}
