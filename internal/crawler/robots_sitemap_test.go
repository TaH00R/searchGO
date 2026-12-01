package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Verify that sitemap directives are extracted
// correctly from robots.txt.
func TestExtractSitemaps(t *testing.T) {
	body := []byte(`
User-agent: *
Disallow: /private/

Sitemap: https://example.com/sitemap.xml
sitemap: https://example.com/blog.xml.gz
SITEMAP: https://example.com/sitemap.xml

Sitemap: invalid-url
Sitemap: ftp://example.com/sitemap.xml

Sitemap: https://example.com/news.xml # News
`)

	got := extractSitemaps(body)

	want := []string{
		"https://example.com/sitemap.xml",
		"https://example.com/blog.xml.gz",
		"https://example.com/news.xml",
	}

	if len(got) != len(want) {
		t.Fatalf(
			"expected %d sitemaps, got %v",
			len(want),
			got,
		)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf(
				"got %q, want %q",
				got[i],
				want[i],
			)
		}
	}
}

// Verify cache reuse and defensive copying
// of sitemap declarations.
func TestSitemapsContextCache(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)

			fmt.Fprintf(w, `
User-agent: *
Allow: /
Sitemap: http://%s/sitemap.xml
`, r.Host)
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	ctx := context.Background()

	first, err := manager.SitemapsContext(
		ctx,
		server.URL,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(first) != 1 {
		t.Fatalf(
			"incorrect sitemap declarations: %v",
			first,
		)
	}

	first[0] = "corrupted"

	second, err := manager.SitemapsContext(
		ctx,
		server.URL,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(second) != 1 ||
		second[0] != server.URL+"/sitemap.xml" {

		t.Fatal("cached sitemap data was modified")
	}

	if requests.Load() != 1 {
		t.Fatalf(
			"expected one robots request, got %d",
			requests.Load(),
		)
	}
}
