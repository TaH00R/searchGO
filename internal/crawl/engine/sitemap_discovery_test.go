package engine

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	fetch "search-engine/internal/crawl/fetcher"
	robotrules "search-engine/internal/crawl/robots"
	"search-engine/internal/crawl/sitemap"
)

func newSitemapTestDependencies(
	t *testing.T,
) (*fetch.Fetcher, *robotrules.RobotsManager) {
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

	return fetcher, robots
}

func TestDiscoverSitemapIndex(t *testing.T) {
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

			base := "http://" + r.Host

			w.Header().Set(
				"Content-Type",
				"application/xml",
			)

			switch r.URL.Path {
			case "/sitemap.xml":
				fmt.Fprintf(w, `
<sitemapindex>
    <sitemap>
        <loc>%s/articles.xml</loc>
    </sitemap>
    <sitemap>
        <loc>%s/archive.xml</loc>
    </sitemap>
</sitemapindex>`, base, base)

			case "/articles.xml":
				fmt.Fprintf(w, `
<urlset>
    <url><loc>%s/a</loc></url>
    <url><loc>%s/b</loc></url>
</urlset>`, base, base)

			case "/archive.xml":
				fmt.Fprintf(w, `
<sitemapindex>
    <sitemap>
        <loc>%s/sitemap.xml</loc>
    </sitemap>
    <sitemap>
        <loc>%s/older.xml</loc>
    </sitemap>
</sitemapindex>`, base, base)

			case "/older.xml":
				fmt.Fprintf(w, `
<urlset>
    <url><loc>%s/b</loc></url>
    <url><loc>%s/c</loc></url>
</urlset>`, base, base)

			default:
				http.NotFound(w, r)
			}
		}),
	)

	defer server.Close()

	fetcher, robots := newSitemapTestDependencies(t)

	result, err := DiscoverSitemaps(
		context.Background(),
		server.URL,
		[]string{server.URL + "/sitemap.xml"},
		fetcher,
		robots,
		sitemap.DefaultSitemapPolicy(),
		DefaultRetryPolicy(),
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	if requests.Load() != 4 {
		t.Fatalf(
			"expected 4 sitemap requests, got %d",
			requests.Load(),
		)
	}

	if result.SitemapsFetched != 4 {
		t.Fatal("incorrect sitemap count")
	}

	if len(result.URLs) != 3 {
		t.Fatalf(
			"expected 3 unique URLs, got %v",
			result.URLs,
		)
	}

	expected := []string{
		server.URL + "/a",
		server.URL + "/b",
		server.URL + "/c",
	}

	for i, target := range expected {
		if result.URLs[i] != target {
			t.Fatalf("incorrect URLs: %v", result.URLs)
		}
	}
}

func TestDiscoverSitemapRetry(t *testing.T) {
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

			if requests.Add(1) <= 2 {
				w.WriteHeader(
					http.StatusServiceUnavailable,
				)
				return
			}

			fmt.Fprintf(w, `
<urlset>
    <url>
        <loc>http://%s/article</loc>
    </url>
</urlset>`, r.Host)
		}),
	)

	defer server.Close()

	fetcher, robots := newSitemapTestDependencies(t)

	retryPolicy := RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  time.Millisecond,
		MaxDelay:   10 * time.Millisecond,
	}

	result, err := DiscoverSitemaps(
		context.Background(),
		server.URL,
		[]string{server.URL + "/sitemap.xml"},
		fetcher,
		robots,
		sitemap.DefaultSitemapPolicy(),
		retryPolicy,
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	if requests.Load() != 3 ||
		result.SitemapsRetried != 2 ||
		result.SitemapsFetched != 1 ||
		len(result.URLs) != 1 {

		t.Fatalf(
			"incorrect retry result: %+v",
			result,
		)
	}
}

func TestDiscoverSitemapScope(t *testing.T) {
	var externalRequests atomic.Int64

	external := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			externalRequests.Add(1)
		}),
	)

	defer external.Close()

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			fmt.Fprintf(w, `
<sitemapindex>
    <sitemap>
        <loc>%s/sitemap.xml</loc>
    </sitemap>
</sitemapindex>`, external.URL)
		}),
	)

	defer server.Close()

	fetcher, robots := newSitemapTestDependencies(t)

	result, err := DiscoverSitemaps(
		context.Background(),
		server.URL,
		[]string{server.URL + "/sitemap.xml"},
		fetcher,
		robots,
		sitemap.DefaultSitemapPolicy(),
		DefaultRetryPolicy(),
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	if externalRequests.Load() != 0 {
		t.Fatal("external sitemap was accessed")
	}

	if result.SitemapsFetched != 1 ||
		len(result.URLs) != 0 {

		t.Fatalf("incorrect scope result: %+v", result)
	}
}

func TestDiscoverSitemapRobotsBlocked(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, `
User-agent: *
Disallow: /sitemap.xml
`)
				return
			}

			requests.Add(1)
		}),
	)

	defer server.Close()

	fetcher, robots := newSitemapTestDependencies(t)

	result, err := DiscoverSitemaps(
		context.Background(),
		server.URL,
		[]string{server.URL + "/sitemap.xml"},
		fetcher,
		robots,
		sitemap.DefaultSitemapPolicy(),
		DefaultRetryPolicy(),
		100,
	)

	if err != nil {
		t.Fatal(err)
	}

	if requests.Load() != 0 ||
		result.SitemapsBlocked != 1 {

		t.Fatalf(
			"robots restriction violated: %+v",
			result,
		)
	}
}

func TestDiscoverSitemapURLLimit(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			fmt.Fprint(w, "<urlset>")

			for i := 0; i < 100; i++ {
				fmt.Fprintf(w,
					"<url><loc>http://%s/page/%d</loc></url>",
					r.Host,
					i,
				)
			}

			fmt.Fprint(w, "</urlset>")
		}),
	)

	defer server.Close()

	fetcher, robots := newSitemapTestDependencies(t)

	result, err := DiscoverSitemaps(
		context.Background(),
		server.URL,
		[]string{server.URL + "/sitemap.xml"},
		fetcher,
		robots,
		sitemap.DefaultSitemapPolicy(),
		DefaultRetryPolicy(),
		10,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.URLs) != 10 {
		t.Fatalf(
			"expected 10 URLs, got %d",
			len(result.URLs),
		)
	}
}
