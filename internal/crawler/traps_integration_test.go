package crawler

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Verify that trap URLs never reach the fetcher.
func TestCrawlerTrapFiltering(t *testing.T) {
	var pageRequests atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.URL.Path == "/robots.txt" {
				integrationRobots(w)

				return
			}

			pageRequests.Add(1)

			if r.URL.Path == "/" {
				integrationHTML(w, `
                    Root document

                    <a href="/valid">Valid</a>

                    <a href="/valid?utm_source=test">
                        Tracking duplicate
                    </a>

                    <a href="/articles?page=99999">
                        Pagination trap
                    </a>

                    <a href="/a/a/a/a/">
                        Recursive trap
                    </a>
                `)

				return
			}

			integrationHTML(
				w,
				"Document at "+r.URL.Path,
			)
		}),
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if pageRequests.Load() != 2 {
		t.Fatalf(
			"expected 2 HTTP requests, got %d",
			pageRequests.Load(),
		)
	}

	if stats.Discovered != 2 ||
		stats.Attempted != 2 ||
		stats.Stored != 2 ||
		stats.TrapRejected != 2 {

		t.Fatalf(
			"incorrect trap filtering: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 2)
}

// Ensure an origin cannot exceed its configured
// discovery budget.
func TestCrawlerOriginDiscoveryBudget(t *testing.T) {
	var requests atomic.Int64

	server := newIntegrationSite(
		1,
		100,
		&requests,
	)

	defer server.Close()

	config := integrationConfig(
		[]string{server.URL},
		100,
	)

	config.MaxDiscoveredPerOrigin = 10

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if requests.Load() != 10 {
		t.Fatalf(
			"origin budget exceeded: %d requests",
			requests.Load(),
		)
	}

	if stats.Discovered != 10 ||
		stats.Attempted != 10 ||
		stats.Stored != 10 ||
		stats.OriginBudgetRejected != 90 {

		t.Fatalf(
			"incorrect budget accounting: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 10)
}

// Verify that each origin maintains its own
// independent discovery budget.
func TestCrawlerIndependentOriginBudgets(t *testing.T) {
	var requestsA atomic.Int64
	var requestsB atomic.Int64

	serverA := newIntegrationSite(
		1,
		20,
		&requestsA,
	)

	defer serverA.Close()

	serverB := newIntegrationSite(
		2,
		20,
		&requestsB,
	)

	defer serverB.Close()

	config := integrationConfig(
		[]string{serverA.URL, serverB.URL},
		100,
	)

	config.MaxDiscoveredPerOrigin = 5

	engine, storage, path := newTestCoordinator(
		t,
		config,
	)

	stats := runTestCoordinator(t, engine)

	if requestsA.Load() != 5 ||
		requestsB.Load() != 5 {

		t.Fatalf(
			"incorrect origin budgets: A=%d B=%d",
			requestsA.Load(),
			requestsB.Load(),
		)
	}

	if stats.Stored != 10 ||
		stats.Discovered != 10 ||
		stats.Attempted != 10 ||
		stats.OriginBudgetRejected != 30 {

		t.Fatalf(
			"incorrect crawl statistics: %+v",
			stats,
		)
	}

	assertIntegrationAccounting(t, stats)
	assertIntegrationOutput(t, storage, path, 10)
}
