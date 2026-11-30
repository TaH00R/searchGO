package crawler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRobotsManager(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			req *http.Request,
		) {
			if req.URL.Path == "/robots.txt" {
				requests.Add(1)

				w.Header().Set(
					"Content-Type",
					"text/plain",
				)

				fmt.Fprint(w, `
User-agent: *
Disallow: /private/
Allow: /private/public/
`)
				return
			}

			http.NotFound(w, req)
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"MySearchBot/0.1",
		"MySearchBot",
		time.Millisecond,
	)

	defer manager.CloseIdleConnections()

	tests := []struct {
		path    string
		allowed bool
	}{
		{"/", true},
		{"/about", true},
		{"/private/data", false},
		{"/private/public/article", true},
	}

	for _, test := range tests {
		allowed, err := manager.Allowed(
			server.URL + test.path,
		)

		if err != nil {
			t.Fatal(err)
		}

		if allowed != test.allowed {
			t.Errorf(
				"%s: expected %v, got %v",
				test.path,
				test.allowed,
				allowed,
			)
		}
	}

	if requests.Load() != 1 {
		t.Errorf(
			"expected 1 robots request, got %d",
			requests.Load(),
		)
	}
}

func TestRobotsConcurrentCache(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)

			time.Sleep(30 * time.Millisecond)

			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	var wg sync.WaitGroup

	const workers = 32

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			allowed, err := manager.Allowed(
				server.URL + "/page",
			)

			if err != nil {
				t.Errorf("allowed failed: %v", err)
				return
			}

			if !allowed {
				t.Error("page should be allowed")
			}
		}()
	}

	wg.Wait()

	if requests.Load() != 1 {
		t.Fatalf(
			"expected 1 robots fetch, got %d",
			requests.Load(),
		)
	}

	t.Logf(
		"%d workers shared %d robots request",
		workers,
		requests.Load(),
	)
}

func TestRobotsIndependentOrigins(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})

	slow := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			started <- struct{}{}

			select {
			case <-release:
			case <-r.Context().Done():
			}

			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer slow.Close()
	defer close(release)

	fast := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer fast.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	slowCtx, slowCancel := context.WithCancel(
		context.Background(),
	)
	defer slowCancel()

	slowResult := make(chan error, 1)

	go func() {
		_, err := manager.AllowedContext(
			slowCtx,
			slow.URL,
		)

		slowResult <- err
	}()

	select {
	case <-started:

	case <-time.After(3 * time.Second):
		t.Fatal("slow request did not start")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)
	defer cancel()

	allowed, err := manager.AllowedContext(
		ctx,
		fast.URL,
	)

	if err != nil || !allowed {
		t.Fatalf(
			"independent origin was blocked: %v",
			err,
		)
	}

	slowCancel()

	select {
	case <-slowResult:

	case <-time.After(3 * time.Second):
		t.Fatal("slow request did not terminate")
	}
}

func TestRobotsConcurrentPacing(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer server.Close()

	const delay = 25 * time.Millisecond
	const workers = 8

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		delay,
	)

	defer manager.CloseIdleConnections()

	if _, err := manager.Allowed(server.URL); err != nil {
		t.Fatal(err)
	}

	start := time.Now()

	var wg sync.WaitGroup
	var successful atomic.Int64

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if err := manager.Wait(server.URL); err != nil {
				t.Errorf("wait failed: %v", err)
				return
			}

			successful.Add(1)
		}()
	}

	wg.Wait()

	elapsed := time.Since(start)

	if successful.Load() != workers {
		t.Fatal("not all workers completed")
	}

	minimum := time.Duration(workers-1) * delay

	if elapsed < minimum {
		t.Fatalf(
			"pacing too fast: %v, expected >= %v",
			elapsed,
			minimum,
		)
	}

	t.Logf(
		"%d permits granted over %v",
		workers,
		elapsed,
	)
}

func TestRobotsGateCancellation(t *testing.T) {
	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	origin := "https://example.com"
	state := manager.getOriginState(origin)

	if err := state.lock(context.Background()); err != nil {
		t.Fatal(err)
	}

	defer state.unlock()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Millisecond,
	)

	defer cancel()

	_, err := manager.AllowedContext(ctx, origin)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"expected deadline exceeded, got %v",
			err,
		)
	}
}

func TestRobotsDelayCancellation(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		5*time.Second,
	)

	defer manager.CloseIdleConnections()

	if _, err := manager.Allowed(server.URL); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Millisecond,
	)

	defer cancel()

	err := manager.WaitContext(ctx, server.URL)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"expected deadline exceeded, got %v",
			err,
		)
	}
}

func TestRobotsErrorCache(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)

			w.WriteHeader(
				http.StatusServiceUnavailable,
			)
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	for i := 0; i < 10; i++ {
		allowed, err := manager.Allowed(server.URL)

		if err == nil || allowed {
			t.Fatal("failed robots request was accepted")
		}
	}

	if requests.Load() != 1 {
		t.Fatalf(
			"expected 1 failed fetch, got %d",
			requests.Load(),
		)
	}
}

func TestRobotsCancellationRecovery(t *testing.T) {
	var requests atomic.Int64

	started := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			n := requests.Add(1)

			if n == 1 {
				close(started)

				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
				}

				return
			}

			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	result := make(chan error, 1)

	go func() {
		_, err := manager.AllowedContext(
			ctx,
			server.URL,
		)

		result <- err
	}()

	select {
	case <-started:
		cancel()

	case <-time.After(3 * time.Second):
		t.Fatal("robots request did not start")
	}

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"expected cancellation, got %v",
				err,
			)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("request was not cancelled")
	}

	allowed, err := manager.Allowed(server.URL)

	if err != nil || !allowed {
		t.Fatalf(
			"cache recovery failed: %v",
			err,
		)
	}

	if requests.Load() != 2 {
		t.Fatal("expected a fresh robots request")
	}
}

func TestRobotsCacheExpiration(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requests.Add(1)

			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		0,
	)

	defer manager.CloseIdleConnections()

	if _, err := manager.Allowed(server.URL); err != nil {
		t.Fatal(err)
	}

	state := manager.getOriginState(server.URL)

	if err := state.lock(context.Background()); err != nil {
		t.Fatal(err)
	}

	state.rules.expiresAt = time.Now().Add(-time.Hour)

	state.unlock()

	if _, err := manager.Allowed(server.URL); err != nil {
		t.Fatal(err)
	}

	if requests.Load() != 2 {
		t.Fatalf(
			"expected 2 robots fetches, got %d",
			requests.Load(),
		)
	}
}

func TestRobotsCrawlDelay(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			fmt.Fprint(w, `
User-agent: *
Allow: /
Crawl-delay: 2
`)
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"TestBot/1.0",
		"TestBot",
		time.Millisecond,
	)

	defer manager.CloseIdleConnections()

	if _, err := manager.Allowed(server.URL); err != nil {
		t.Fatal(err)
	}

	state := manager.getOriginState(server.URL)

	if err := state.lock(context.Background()); err != nil {
		t.Fatal(err)
	}

	defer state.unlock()

	if state.rules.delay != 2*time.Second {
		t.Fatalf(
			"expected 2s crawl delay, got %v",
			state.rules.delay,
		)
	}
}
