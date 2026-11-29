package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestCrawlerIntegration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nDisallow: /private\n")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<html><body>Home <a href="/a">A</a><a href="/private">Private</a><a href="/copy">Copy</a><a href="/b">B</a><a href="https://example.com/">External</a></body></html>`)
		case "/a", "/copy":
			fmt.Fprint(w, "<html><body>Unique article A</body></html>")
		case "/b":
			fmt.Fprint(w, "<html><body>Unique article B</body></html>")
		default:
			t.Error("unexpected page request: " + r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	storage, err := NewStorage(filepath.Join(t.TempDir(), "docs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := storage.Close(); err != nil {
			t.Error(err)
		}
	}()
	c, err := NewCrawler(Config{Seeds: []string{server.URL}, MaxPages: 3, MaxDepth: 1, MaxAttempts: 10, MaxDiscovered: 20}, NewFetcher(time.Second, "MySearchBot/0.1", 1<<20), NewRobotsManager("MySearchBot/0.1", "MySearchBot", time.Millisecond), storage)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := c.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.Stored != 3 || stats.Blocked != 1 || stats.Duplicates != 1 || stats.Discovered != 5 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
