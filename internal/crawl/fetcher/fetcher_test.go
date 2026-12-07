package fetcher

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestFetcher(t *testing.T) *Fetcher {
	t.Helper()

	f := NewFetcher(
		5*time.Second,
		"TestCrawler/1.0",
		1024*1024,
	)

	t.Cleanup(f.CloseIdleConnections)

	return f
}

func TestFetcherSuccess(t *testing.T) {
	html := "<html><body>Hello World</body></html>"

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, html)
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	result, err := f.Fetch(server.URL)

	if err != nil {
		t.Fatal(err)
	}

	if result.StatusCode != http.StatusOK {
		t.Fatal("incorrect status code")
	}

	if string(result.Body) != html {
		t.Fatal("incorrect response body")
	}

	if result.FinalURL != server.URL {
		t.Fatal("incorrect final URL")
	}
}

func TestFetcherUserAgent(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.UserAgent() != "TestCrawler/1.0" {
				t.Errorf(
					"unexpected user agent: %s",
					r.UserAgent(),
				)
			}

			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html>OK</html>")
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	if _, err := f.Fetch(server.URL); err != nil {
		t.Fatal(err)
	}
}

func TestFetcherHTTPError(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.WriteHeader(http.StatusTooManyRequests)
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	_, err := f.Fetch(server.URL)

	var statusErr *HTTPStatusError

	if !errors.As(err, &statusErr) {
		t.Fatalf("expected HTTPStatusError, got %v", err)
	}

	if statusErr.StatusCode != http.StatusTooManyRequests {
		t.Fatal("incorrect HTTP error status")
	}
}

func TestFetcherInvalidContentType(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			fmt.Fprint(w, `{"message":"hello"}`)
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	_, err := f.Fetch(server.URL)

	if err == nil {
		t.Fatal("non-HTML content was accepted")
	}
}

func TestFetcherBodyLimit(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set("Content-Type", "text/html")

			fmt.Fprint(
				w,
				strings.Repeat("a", 2048),
			)
		}),
	)

	defer server.Close()

	f := NewFetcher(
		5*time.Second,
		"TestCrawler/1.0",
		1024,
	)

	defer f.CloseIdleConnections()

	_, err := f.Fetch(server.URL)

	if err == nil {
		t.Fatal("oversized body was accepted")
	}
}

func TestFetcherStreamingBodyLimit(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)

			w.(http.Flusher).Flush()

			fmt.Fprint(
				w,
				strings.Repeat("a", 4096),
			)
		}),
	)

	defer server.Close()

	f := NewFetcher(
		5*time.Second,
		"TestCrawler/1.0",
		1024,
	)

	defer f.CloseIdleConnections()

	_, err := f.Fetch(server.URL)

	if err == nil {
		t.Fatal("oversized streamed body was accepted")
	}
}

func TestFetcherCancellation(t *testing.T) {
	started := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			close(started)

			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	result := make(chan error, 1)

	go func() {
		_, err := f.FetchContext(ctx, server.URL)
		result <- err
	}()

	select {
	case <-started:
		cancel()

	case err := <-result:
		t.Fatalf("request ended prematurely: %v", err)

	case <-time.After(3 * time.Second):
		t.Fatal("request never started")
	}

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"expected context cancellation, got %v",
				err,
			)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("request did not cancel")
	}
}

func TestFetcherTimeout(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
				w.Header().Set(
					"Content-Type",
					"text/html",
				)

				fmt.Fprint(w, "<html>OK</html>")
			}
		}),
	)

	defer server.Close()

	f := NewFetcher(
		50*time.Millisecond,
		"TestCrawler/1.0",
		1024*1024,
	)

	defer f.CloseIdleConnections()

	_, err := f.Fetch(server.URL)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestFetcherRedirect(t *testing.T) {
	var redirected atomic.Bool

	destination := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			redirected.Store(true)
		}),
	)

	defer destination.Close()

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			http.Redirect(
				w,
				r,
				destination.URL,
				http.StatusFound,
			)
		}),
	)

	defer server.Close()

	f := newTestFetcher(t)

	_, err := f.Fetch(server.URL)

	var statusErr *HTTPStatusError

	if !errors.As(err, &statusErr) {
		t.Fatalf("expected redirect status error, got %v", err)
	}

	if statusErr.StatusCode != http.StatusFound {
		t.Fatal("incorrect redirect status")
	}

	if statusErr.Location != destination.URL {
		t.Fatal("missing redirect location")
	}
	if redirected.Load() {
		t.Fatal("fetcher followed redirect automatically")
	}
}

func TestFetcherConcurrent(t *testing.T) {
	var active atomic.Int64
	var peak atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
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

			time.Sleep(20 * time.Millisecond)

			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html>OK</html>")
		}),
	)

	defer server.Close()

	config := DefaultFetcherConfig()
	config.MaxConnsPerHost = 4
	config.MaxIdleConnsPerHost = 4

	f := NewFetcherWithConfig(config)

	defer f.CloseIdleConnections()

	var wg sync.WaitGroup
	var successful atomic.Int64

	const requests = 32

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			url := fmt.Sprintf(
				"%s/page/%d",
				server.URL,
				id,
			)

			_, err := f.Fetch(url)

			if err != nil {
				t.Errorf("request failed: %v", err)
				return
			}

			successful.Add(1)
		}(i)
	}

	wg.Wait()

	if successful.Load() != requests {
		t.Fatalf(
			"expected %d successful requests, got %d",
			requests,
			successful.Load(),
		)
	}

	if peak.Load() < 2 {
		t.Fatal("requests did not execute concurrently")
	}

	if peak.Load() > 4 {
		t.Fatalf(
			"connection limit exceeded: %d",
			peak.Load(),
		)
	}

	t.Logf("Peak concurrent requests: %d", peak.Load())
}

func TestFetcherConnectionReuse(t *testing.T) {
	var connections atomic.Int64

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html>OK</html>")
		}),
	)

	server.Config.ConnState = func(
		conn net.Conn,
		state http.ConnState,
	) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}

	server.Start()

	defer server.Close()

	f := newTestFetcher(t)

	const requests = 20

	for i := 0; i < requests; i++ {
		_, err := f.Fetch(server.URL)

		if err != nil {
			t.Fatal(err)
		}
	}

	if connections.Load() != 1 {
		t.Fatalf(
			"expected 1 reused connection, got %d",
			connections.Load(),
		)
	}

	t.Logf(
		"%d requests using %d TCP connection",
		requests,
		connections.Load(),
	)
}
