package engine

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"search-engine/internal/crawl/frontier"
)

func TestResolveRedirect(t *testing.T) {
	for _, tc := range []struct{ location, want string }{{"/doc/", "https://example.com/doc/"}, {"next", "https://example.com/docs/next"}, {"https://other.com/page", "https://other.com/page"}, {"/page?utm_source=test", "https://example.com/page"}} {
		got, err := resolveRedirect("https://example.com/docs/start", tc.location)
		if err != nil || got != tc.want {
			t.Fatalf("%q: %s %v", tc.location, got, err)
		}
	}
	for _, location := range []string{"", "javascript:alert(1)", "ftp://example.com/file", "https://user:password@example.com/", "%invalid"} {
		if _, err := resolveRedirect("https://example.com/", location); err == nil {
			t.Fatalf("accepted %q", location)
		}
	}
}

func TestRedirectIntegration(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var forbidden atomic.Int64
			outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forbidden.Add(1) }))
			defer outside.Close()
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/robots.txt":
					fmt.Fprint(w, "User-agent: *\nDisallow: /private\n")
				case "/":
					integrationHTML(w, `Root <a href="/jump">J</a><a href="/loop">L</a><a href="/blocked">B</a><a href="/outside">O</a><a href="/bad">X</a>`)
				case "/jump":
					http.Redirect(w, r, "/target", 301)
				case "/target":
					integrationHTML(w, "Unique target")
				case "/loop":
					http.Redirect(w, r, "/loop2", 302)
				case "/loop2":
					http.Redirect(w, r, "/loop", 308)
				case "/blocked":
					http.Redirect(w, r, "/private", 307)
				case "/private":
					forbidden.Add(1)
				case "/outside":
					http.Redirect(w, r, outside.URL, 303)
				case "/bad":
					w.WriteHeader(301)
				default:
					http.NotFound(w, r)
				}
			}))
			defer site.Close()
			config := integrationConfig([]string{site.URL}, 20)
			config.MaxDepth = 1
			if backend == "sqlite" {
				f, err := frontier.NewSQLiteFrontier(context.Background(), filepath.Join(t.TempDir(), "frontier.db"), config.MaxDiscovered)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				config.Frontier = f
			}
			engine, _, _ := newTestCoordinator(t, config)
			stats := runTestCoordinator(t, engine)
			if stats.Stored != 2 || stats.Redirected != 4 || stats.Blocked != 2 || stats.Failed != 1 || forbidden.Load() != 0 {
				t.Fatalf("unexpected redirect outcomes: %+v forbidden=%d", stats, forbidden.Load())
			}
			assertIntegrationAccounting(t, stats)
		})
	}
}
