package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	storage "search-engine/internal/corpus"
	"search-engine/internal/crawl/frontier"
)

func waitForLifecycleState(
	t *testing.T,
	engine *Crawler,
	expected LifecycleState,
) {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	for {
		state, changed := engine.ObserveState()

		if state == expected {
			return
		}

		if state == StateFinished {
			t.Fatalf(
				"crawler finished before reaching %s",
				expected,
			)
		}

		select {
		case <-changed:

		case <-ctx.Done():
			t.Fatalf(
				"expected state %s, got %s",
				expected,
				engine.State(),
			)
		}
	}
}

func TestLifecycleIntegrationPauseResume(t *testing.T) {
	for _, backend := range []string{
		"memory",
		"sqlite",
	} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			defer cancel()

			entered := make(chan struct{}, 1)
			release := make(chan struct{})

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

					switch r.URL.Path {
					case "/":
						select {
						case entered <- struct{}{}:
						default:
						}

						select {
						case <-release:

						case <-r.Context().Done():
							return
						}

						integrationHTML(
							w,
							`Root document
							<a href="/next">Next</a>`,
						)

					case "/next":
						integrationHTML(
							w,
							"Second unique document",
						)

					default:
						http.NotFound(w, r)
					}
				}),
			)

			defer server.Close()
			defer cancel()

			config := integrationConfig(
				[]string{server.URL},
				2,
			)

			if backend == "sqlite" {
				f, err := frontier.NewSQLiteFrontier(
					ctx,
					t.TempDir()+"/frontier.db",
					config.MaxDiscovered,
				)

				if err != nil {
					t.Fatal(err)
				}

				defer f.Close()

				config.Frontier = f
			}

			engine, documents, path :=
				newTestCoordinator(t, config)

			defer documents.Close()

			type outcome struct {
				stats CrawlStats
				err   error
			}

			done := make(chan outcome, 1)
			exited := make(chan struct{})

			go func() {
				defer close(exited)

				stats, err := engine.Run(ctx)

				done <- outcome{
					stats: stats,
					err:   err,
				}
			}()

			defer func() {
				cancel()
				<-exited
			}()

			select {
			case <-entered:

			case <-time.After(5 * time.Second):
				t.Fatal("initial request did not start")
			}

			if err := engine.Pause(); err != nil {
				t.Fatal(err)
			}

			if engine.State() != StatePausing {
				t.Fatal("expected pausing state")
			}

			close(release)

			waitForLifecycleState(
				t,
				engine,
				StatePaused,
			)

			if documents.Count() != 1 {
				t.Fatal("outstanding document not stored")
			}

			recovery, err :=
				storage.InspectDocumentStorage(path)

			if err != nil || recovery.Documents != 1 {
				t.Fatal("paused storage inconsistent", err)
			}

			time.Sleep(100 * time.Millisecond)

			if requests.Load() != 1 {
				t.Fatal("new page fetched during pause")
			}

			if err := engine.Resume(); err != nil {
				t.Fatal(err)
			}

			select {
			case result := <-done:
				if result.err != nil {
					t.Fatal(result.err)
				}

				if result.stats.Stored != 2 {
					t.Fatalf(
						"expected two documents: %+v",
						result.stats,
					)
				}

				assertIntegrationAccounting(
					t,
					result.stats,
				)

			case <-time.After(5 * time.Second):
				t.Fatal("resumed crawler did not finish")
			}

			if engine.State() != StateFinished {
				t.Fatal("incorrect final lifecycle state")
			}
		})
	}
}

func TestLifecycleIntegrationStop(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	entered := make(chan struct{}, 1)

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)
				return
			}

			select {
			case entered <- struct{}{}:
			default:
			}

			<-r.Context().Done()
		}),
	)

	defer server.Close()
	defer cancel()

	config := integrationConfig(
		[]string{server.URL},
		10,
	)

	engine, documents, _ :=
		newTestCoordinator(t, config)

	defer documents.Close()

	done := make(chan error, 1)
	exited := make(chan struct{})

	go func() {
		defer close(exited)

		_, err := engine.Run(ctx)

		done <- err
	}()

	defer func() {
		cancel()
		<-exited
	}()

	select {
	case <-entered:

	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}

	if err := engine.Stop(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"expected cancellation, got %v",
				err,
			)
		}

	case <-time.After(5 * time.Second):
		t.Fatal("crawler did not stop")
	}

	if engine.State() != StateFinished {
		t.Fatal("crawler cleanup did not finish")
	}
}
