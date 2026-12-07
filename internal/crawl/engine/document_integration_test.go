package engine

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	storage "search-engine/internal/corpus"
	"search-engine/internal/crawl/frontier"
	"search-engine/internal/document"
)

func TestWorkerDocumentIntegration(t *testing.T) {
	tests := []struct {
		name, body string
		limit      int
		status     CrawlStatus
		links      []string
	}{
		{"Metadata", `<html lang="en"><head><title>Search Engines</title><meta name="description" content="Learning search"></head><body><nav><a href="/home">Home</a></nav><main><h1>Search Engines</h1><p>Go is fast.</p></main><footer><a href="/contact">Contact</a></footer></body></html>`, 0, StatusSuccess, []string{"/home", "/contact"}},
		{"Tokenless", `<main>🚀🔥!!!</main><nav><a href="/next">Next</a></nav>`, 0, StatusEmpty, []string{"/next"}},
		{"Oversized", `<p>This document exceeds the configured limit.</p>`, 16, StatusFailed, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					fmt.Fprint(w, "User-agent: *\nAllow: /\n")
					return
				}
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			original := newTestWorker(t, func(string) bool { return true })
			cfg := document.DefaultConfig()
			if tc.limit > 0 {
				cfg.MaxDocumentSize = tc.limit
			}
			worker := NewWorkerWithDocumentConfig(original.fetcher, original.robots, original.inScope, cfg)
			result := worker.Process(context.Background(), frontier.CrawlTask{URL: server.URL})
			if result.Status != tc.status || !result.Downloaded {
				t.Fatalf("unexpected result: %+v", result)
			}
			if len(result.Links) != len(tc.links) {
				t.Fatalf("unexpected links: %v", result.Links)
			}
			for i, link := range tc.links {
				if result.Links[i] != server.URL+link {
					t.Fatalf("unexpected link: %s", result.Links[i])
				}
			}
			if tc.status != StatusSuccess {
				if result.Document != nil {
					t.Fatal("unexpected document")
				}
				if tc.limit > 0 && !errors.Is(result.Err, document.ErrDocumentTooLarge) {
					t.Fatalf("unexpected error: %v", result.Err)
				}
				return
			}
			doc := result.Document
			if doc == nil || doc.Title != "Search Engines" || doc.Description != "Learning search" || doc.Text != "Search Engines Go is fast." || doc.Language != "en" || doc.Length != 5 || !reflect.DeepEqual(doc.Headings, []string{"Search Engines"}) {
				t.Fatalf("unexpected document: %+v", doc)
			}
			hash := document.Fingerprint(doc.Text)
			if doc.Fingerprint != hex.EncodeToString(hash[:]) || doc.ContentHash != storage.ContentHash(doc.Text) {
				t.Fatal("incorrect fingerprints")
			}
		})
	}
}
