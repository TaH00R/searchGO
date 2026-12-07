package engine

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	corpus "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	robotrules "search-engine/internal/crawl/robots"
)

func newBenchmarkSite(
	siteID int,
	pages int,
	latency time.Duration,
) *httptest.Server {
	var root strings.Builder

	fmt.Fprintf(
		&root,
		"Root document of site %d ",
		siteID,
	)

	for i := 1; i < pages; i++ {
		fmt.Fprintf(
			&root,
			`<a href="/page/%d">Article %d</a> `,
			i,
			i,
		)
	}

	rootHTML := fmt.Sprintf(
		"<html><body>%s</body></html>",
		root.String(),
	)

	documents := make([]string, pages)

	documents[0] = rootHTML

	for i := 1; i < pages; i++ {
		documents[i] = fmt.Sprintf(
			"<html><head><title>Article %d</title></head>"+
				"<body>Site %d document %d. %s</body></html>",
			i,
			siteID,
			i,
			strings.Repeat(
				"Search engine indexing and retrieval. ",
				32,
			),
		)
	}

	return httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				w.Header().Set(
					"Content-Type",
					"text/plain",
				)

				fmt.Fprint(
					w,
					"User-agent: *\nAllow: /\n",
				)

				return
			}

			if latency > 0 {
				timer := time.NewTimer(latency)
				defer timer.Stop()

				select {
				case <-timer.C:

				case <-r.Context().Done():
					return
				}
			}

			w.Header().Set(
				"Content-Type",
				"text/html",
			)

			if r.URL.Path == "/" {
				fmt.Fprint(w, documents[0])
				return
			}

			id, err := strconv.Atoi(
				strings.TrimPrefix(
					r.URL.Path,
					"/page/",
				),
			)

			if err != nil || id < 1 || id >= pages {
				http.NotFound(w, r)
				return
			}

			fmt.Fprint(w, documents[id])
		}),
	)
}

func benchmarkCrawler(
	b *testing.B,
	latency time.Duration,
) {
	const origins = 64
	const pagesPerOrigin = 32
	const total = origins * pagesPerOrigin

	previousLogger := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(previousLogger)

	seeds := make([]string, 0, origins)

	for i := 0; i < origins; i++ {
		server := newBenchmarkSite(
			i,
			pagesPerOrigin,
			latency,
		)

		b.Cleanup(server.Close)

		seeds = append(seeds, server.URL)
	}

	for _, workers := range []int{
		1, 8, 16, 32, 64,
	} {
		b.Run(
			fmt.Sprintf("workers_%d", workers),
			func(b *testing.B) {
				b.ReportAllocs()
				b.StopTimer()

				dir := b.TempDir()

				var elapsed time.Duration
				var stored int64

				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					path := filepath.Join(
						dir,
						fmt.Sprintf(
							"documents_%d.jsonl",
							i,
						),
					)

					fetcher := fetch.NewFetcher(
						15*time.Second,
						"BenchmarkBot/1.0",
						5*1024*1024,
					)

					robots := robotrules.NewRobotsManager(
						"BenchmarkBot/1.0",
						"BenchmarkBot",
						0,
					)

					storage, err := corpus.NewStorage(path)

					if err != nil {
						b.Fatal(err)
					}

					config := Config{
						Seeds:         seeds,
						MaxPages:      total,
						MaxDepth:      1,
						MaxAttempts:   total,
						MaxDiscovered: total,

						Workers:   workers,
						QueueSize: workers * 2,
					}

					engine, err := NewCrawler(
						config,
						fetcher,
						robots,
						storage,
					)

					if err != nil {
						storage.Close()
						fetcher.CloseIdleConnections()
						robots.CloseIdleConnections()
						b.Fatal(err)
					}

					ctx, cancel := context.WithTimeout(
						context.Background(),
						2*time.Minute,
					)

					b.StartTimer()

					start := time.Now()

					stats, crawlErr := engine.Run(ctx)

					duration := time.Since(start)

					b.StopTimer()

					cancel()

					closeErr := storage.Close()

					fetcher.CloseIdleConnections()
					robots.CloseIdleConnections()

					if crawlErr != nil {
						b.Fatal(crawlErr)
					}

					if closeErr != nil {
						b.Fatal(closeErr)
					}

					if stats.Stored != total ||
						stats.Downloaded != total ||
						stats.Attempted != total {

						b.Fatalf(
							"incomplete crawl: %+v",
							stats,
						)
					}

					if stats.Failed != 0 ||
						stats.Duplicates != 0 ||
						stats.Cancelled != 0 {

						b.Fatalf(
							"unexpected outcomes: %+v",
							stats,
						)
					}

					elapsed += duration
					stored += int64(stats.Stored)

					if err := os.Remove(path); err != nil {
						b.Fatal(err)
					}
				}

				b.ReportMetric(
					float64(stored)/elapsed.Seconds(),
					"pages/sec",
				)

				b.ReportMetric(
					float64(stored)/float64(b.N),
					"pages/op",
				)

				b.ReportMetric(
					float64(elapsed.Milliseconds())/
						float64(b.N),
					"ms/crawl",
				)
			},
		)
	}
}

func BenchmarkCrawlerLocal(b *testing.B) {
	benchmarkCrawler(b, 0)
}

func BenchmarkCrawlerNetwork(b *testing.B) {
	benchmarkCrawler(
		b,
		10*time.Millisecond,
	)
}
