package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	storage "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	"search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
)

func newBackendBenchmarkOrigins(b *testing.B, origins, pagesPerOrigin int) []string {
	b.Helper()
	seeds := make([]string, 0, origins)
	for origin := 0; origin < origins; origin++ {
		originID := origin
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/robots.txt":
				fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprintf(w, "<html><body>Origin %d", originID)
				for j := 0; j < pagesPerOrigin-1; j++ {
					fmt.Fprintf(w, `<a href="/page/%d">Page %d</a>`, j, j)
				}
				fmt.Fprint(w, "</body></html>")
			default:
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprintf(w, "<html><body>Unique document from origin %d. Document path: %s</body></html>", originID, r.URL.Path)
			}
		}))
		b.Cleanup(server.Close)
		seeds = append(seeds, server.URL)
	}
	return seeds
}
func BenchmarkCrawlerBackends(b *testing.B) {
	const originCount = 16
	const pagesPerOrigin = 128
	const total = originCount * pagesPerOrigin
	previousWriter := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(previousWriter)
	seeds := newBackendBenchmarkOrigins(b, originCount, pagesPerOrigin)
	for _, backend := range []string{"memory", "sqlite"} {
		for _, workers := range []int{1, 8, 16, 32} {
			b.Run(fmt.Sprintf("%s/workers_%d", backend, workers), func(b *testing.B) {
				b.StopTimer()
				dir := b.TempDir()
				b.ReportAllocs()
				b.ResetTimer()
				var dbBytes int64
				for j := 0; j < b.N; j++ {
					dbPath := filepath.Join(dir, fmt.Sprintf("crawl-%d.db", j))
					f := newBenchmarkFrontier(b, backend, dbPath, total)
					s, err := storage.NewStorage(filepath.Join(dir, fmt.Sprintf("docs-%d.jsonl", j)))
					if err != nil {
						f.Close()
						b.Fatal(err)
					}
					fetcher := fetch.NewFetcher(5*time.Second, "BenchmarkBot/1.0", 1024*1024)
					robots := robotrules.NewRobotsManager("BenchmarkBot/1.0", "BenchmarkBot", 0)
					engine, err := NewCrawler(Config{Seeds: seeds, MaxPages: total, MaxDepth: 1, MaxAttempts: total * 2, MaxDiscovered: total, Workers: workers, QueueSize: workers * 2, Frontier: f}, fetcher, robots, s)
					if err != nil {
						s.Close()
						f.Close()
						fetcher.CloseIdleConnections()
						robots.CloseIdleConnections()
						b.Fatal(err)
					}
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					b.StartTimer()
					stats, runErr := engine.Run(ctx)
					b.StopTimer()
					cancel()
					closeErr := errors.Join(s.Close(), f.Close())
					fetcher.CloseIdleConnections()
					robots.CloseIdleConnections()
					if err := errors.Join(runErr, closeErr); err != nil {
						b.Fatal(err)
					}
					if stats.Stored != total {
						b.Fatalf("expected %d documents, stored %d", total, stats.Stored)
					}
					if backend == "sqlite" {
						info, err := os.Stat(dbPath)
						if err != nil {
							b.Fatal(err)
						}
						dbBytes += info.Size()
					}
				}
				b.ReportMetric(total, "pages/op")
				b.ReportMetric(float64(total)*float64(b.N)/b.Elapsed().Seconds(), "pages/sec")
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/1e6/float64(b.N), "ms/crawl")
				if backend == "sqlite" {
					b.ReportMetric(float64(dbBytes)/float64(b.N), "db-B/op")
				}
			})
		}
	}
}

func newBenchmarkFrontier(b *testing.B, backend, path string, capacity int) frontier.TaskFrontier {
	b.Helper()
	var f frontier.TaskFrontier
	var err error
	switch backend {
	case "memory":
		f, err = frontier.NewMemoryFrontierAdapter(capacity)
	case "sqlite":
		f, err = frontier.NewSQLiteFrontier(context.Background(), path, capacity)
	default:
		b.Fatalf("invalid backend: %s", backend)
	}
	if err != nil {
		b.Fatal(err)
	}
	return f
}
