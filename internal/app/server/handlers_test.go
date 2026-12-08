package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"search-engine/internal/app/search"
)

func performRequest(
	s *Server,
	method string,
	path string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		path,
		nil,
	)

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(
		recorder,
		request,
	)

	return recorder
}

func decodeResponse[T any](
	t testing.TB,
	recorder *httptest.ResponseRecorder,
) T {
	t.Helper()

	var response T

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&response,
	); err != nil {
		t.Fatal(err)
	}

	return response
}

func TestHealthHandler(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/health",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("unexpected health status")
	}

	response := decodeResponse[StatusResponse](
		t,
		recorder,
	)

	if response.Status != "ok" {
		t.Fatal("incorrect health response")
	}
}

func TestReadyHandler(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/ready",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("unexpected readiness status")
	}

	response := decodeResponse[StatusResponse](
		t,
		recorder,
	)

	if response.Status != "ready" {
		t.Fatal("incorrect readiness response")
	}
}

func TestStatsHandler(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/stats",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("unexpected stats status")
	}

	stats := decodeResponse[search.EngineStats](
		t,
		recorder,
	)

	if stats.Documents != 3 {
		t.Fatal("incorrect document count")
	}

	if stats.Vocabulary != 4 {
		t.Fatal("incorrect vocabulary size")
	}
}

func TestUnavailableEngine(t *testing.T) {
	s := createTestServer(t)
	s.snapshots = &search.SnapshotManager{}

	for _, path := range []string{
		"/ready",
		"/stats",
		"/search?q=go",
	} {
		t.Run(path, func(t *testing.T) {
			recorder := performRequest(
				s,
				http.MethodGet,
				path,
			)

			if recorder.Code != http.StatusServiceUnavailable {
				t.Fatalf(
					"expected 503, got %d",
					recorder.Code,
				)
			}
		})
	}

	recorder := performRequest(
		s,
		http.MethodGet,
		"/health",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("health must remain available")
	}
}

func TestSearchHandler(t *testing.T) {
	s := createTestServer(t)

	tests := []struct {
		name    string
		path    string
		matches int
		results int
	}{
		{
			"SingleTerm",
			"/search?q=go",
			2,
			2,
		},
		{
			"And",
			"/search?q=go+fast&mode=and",
			1,
			1,
		},
		{
			"Or",
			"/search?q=go+fast&mode=or",
			3,
			3,
		},
		{
			"Limit",
			"/search?q=go&k=1",
			2,
			1,
		},
		{
			"MissingTerm",
			"/search?q=nonexistentterm",
			0,
			0,
		},
		{
			"Language",
			"/search?q=go&lang=en",
			2,
			2,
		},
		{
			"TFIDF",
			"/search?q=go&rank=tfidf",
			2,
			2,
		},
		{
			"Boolean",
			"/search?q=go&rank=boolean",
			2,
			2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := performRequest(
				s,
				http.MethodGet,
				tc.path,
			)

			if recorder.Code != http.StatusOK {
				t.Fatalf(
					"unexpected status: %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			response := decodeResponse[search.SearchResponse](
				t,
				recorder,
			)

			if response.TotalMatches != tc.matches {
				t.Fatalf(
					"expected %d matches, got %d",
					tc.matches,
					response.TotalMatches,
				)
			}

			if len(response.Results) != tc.results {
				t.Fatalf(
					"expected %d results, got %d",
					tc.results,
					len(response.Results),
				)
			}

			if !response.TotalMatchesExact {
				t.Fatal("expected exact match count")
			}

			if response.Results == nil {
				t.Fatal("expected JSON result array")
			}
		})
	}
}

func TestSearchStrategies(t *testing.T) {
	s := createTestServer(t)

	base := "/search?q=go+fast&mode=or&k=2"

	recorder := performRequest(
		s,
		http.MethodGet,
		base+"&strategy=reference",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body.String())
	}

	expected := decodeResponse[search.SearchResponse](
		t,
		recorder,
	)

	strategies := []string{
		"auto",
		"daat",
		"maxscore",
		"wand",
		"blockmax",
	}

	for _, strategy := range strategies {
		t.Run(strategy, func(t *testing.T) {
			path := base +
				"&strategy=" + strategy +
				"&exact_count=false"

			recorder := performRequest(
				s,
				http.MethodGet,
				path,
			)

			if recorder.Code != http.StatusOK {
				t.Fatal(recorder.Body.String())
			}

			actual := decodeResponse[search.SearchResponse](
				t,
				recorder,
			)

			if !reflect.DeepEqual(
				expected.Results,
				actual.Results,
			) {
				t.Fatal("ranking mismatch")
			}
		})
	}
}

func TestSearchInvalidRequests(t *testing.T) {
	s := createTestServer(t)

	tests := []struct {
		name string
		path string
	}{
		{"MissingQuery", "/search"},
		{"EmptyQuery", "/search?q="},
		{"Whitespace", "/search?q=+++"},
		{"StopWords", "/search?q=the+and+is"},
		{"InvalidMode", "/search?q=go&mode=bad"},
		{"InvalidRank", "/search?q=go&rank=bad"},
		{"InvalidStrategy", "/search?q=go&strategy=bad"},
		{"ZeroLimit", "/search?q=go&k=0"},
		{"NegativeLimit", "/search?q=go&k=-1"},
		{"NonNumericLimit", "/search?q=go&k=bad"},
		{"ExcessiveLimit", "/search?q=go&k=101"},
		{"InvalidBoolean", "/search?q=go&exact_count=bad"},
		{
			"PruningAND",
			"/search?q=go&strategy=wand&exact_count=false",
		},
		{
			"PruningExactCount",
			"/search?q=go&mode=or&strategy=blockmax",
		},
		{
			"PruningNonBM25",
			"/search?q=go&mode=or&rank=tfidf&strategy=wand&exact_count=false",
		},
		{
			"OversizedQuery",
			"/search?q=" + strings.Repeat("a", 4097),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := performRequest(
				s,
				http.MethodGet,
				tc.path,
			)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			response := decodeResponse[ErrorResponse](
				t,
				recorder,
			)

			if response.Error == "" {
				t.Fatal("missing error message")
			}
		})
	}
}

func TestMalformedQueryParameters(t *testing.T) {
	s := createTestServer(t)

	request := httptest.NewRequest(
		http.MethodGet,
		"/search",
		nil,
	)

	request.URL.RawQuery = "q=%zz"

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatal("expected malformed query error")
	}
}

func TestHTTPMethods(t *testing.T) {
	s := createTestServer(t)

	for _, path := range []string{
		"/search?q=go",
		"/health",
		"/ready",
		"/stats",
	} {
		t.Run(path, func(t *testing.T) {
			recorder := performRequest(
				s,
				http.MethodPost,
				path,
			)

			if recorder.Code != http.StatusMethodNotAllowed {
				t.Fatalf(
					"expected 405, got %d",
					recorder.Code,
				)
			}
		})
	}
}

func TestUnknownEndpoint(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/unknown",
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatal("expected 404")
	}
}

func TestResponseHeaders(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	expected := map[string]string{
		"Content-Type":           "application/json; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
	}

	for key, value := range expected {
		if recorder.Header().Get(key) != value {
			t.Errorf(
				"incorrect header %s",
				key,
			)
		}
	}
}

func TestJSONEncodingFailure(t *testing.T) {
	recorder := httptest.NewRecorder()

	writeJSON(
		recorder,
		http.StatusOK,
		make(chan int),
	)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatal("expected encoding failure")
	}
}

func TestCancelledSearch(t *testing.T) {
	s := createTestServer(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	request := httptest.NewRequest(
		http.MethodGet,
		"/search?q=go",
		nil,
	).WithContext(ctx)

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(recorder, request)

	if recorder.Body.Len() != 0 {
		t.Fatal("cancelled search produced response body")
	}
}

func TestConcurrentHTTPRequests(t *testing.T) {
	s := createTestServer(t)

	paths := []string{
		"/search?q=go",
		"/search?q=rust",
		"/search?q=fast",
		"/search?q=go+fast&mode=or",
		"/search?q=nonexistentterm",
	}

	expected := make(
		[]search.SearchResponse,
		len(paths),
	)

	for i, path := range paths {
		recorder := performRequest(
			s,
			http.MethodGet,
			path,
		)

		if recorder.Code != http.StatusOK {
			t.Fatal(recorder.Body.String())
		}

		response := decodeResponse[search.SearchResponse](
			t,
			recorder,
		)

		response.Timings = search.SearchTimings{}
		expected[i] = response
	}

	const workers = 32
	const iterations = 100

	var wg sync.WaitGroup

	errors := make(chan error, workers)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				q := (id + i) % len(paths)

				recorder := performRequest(
					s,
					http.MethodGet,
					paths[q],
				)

				if recorder.Code != http.StatusOK {
					errors <- fmt.Errorf(
						"worker %d: status %d",
						id,
						recorder.Code,
					)

					return
				}

				var actual search.SearchResponse

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&actual,
				); err != nil {
					errors <- err
					return
				}

				actual.Timings = search.SearchTimings{}

				if !reflect.DeepEqual(
					expected[q],
					actual,
				) {
					errors <- fmt.Errorf(
						"worker %d: response mismatch",
						id,
					)

					return
				}
			}
		}(worker)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}
}

func loadBenchmarkServer(b *testing.B) *Server {
	b.Helper()

	path := filepath.Join(
		"..", "..", "..",
		"data", "index", "ag-news.sgidx",
	)

	engine, _, err := search.LoadEngine(
		path,
		search.DefaultEngineConfig(),
	)

	if err != nil {
		b.Fatal(err)
	}

	s, err := New(engine, DefaultConfig())
	if err != nil {
		b.Fatal(err)
	}

	return s
}

func BenchmarkHTTPHandler(b *testing.B) {
	s := loadBenchmarkServer(b)

	paths := []struct {
		name string
		path string
	}{
		{"Health", "/health"},
		{"Stats", "/stats"},
		{"NewYork", "/search?q=new+york"},
		{"Market", "/search?q=market"},
		{"StockMarket", "/search?q=stock+market"},
		{"UnitedStates", "/search?q=united+states"},
		{"Technology", "/search?q=technology"},
	}

	for _, item := range paths {
		b.Run(item.name, func(b *testing.B) {
			request := httptest.NewRequest(
				http.MethodGet,
				item.path,
				nil,
			)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				recorder := httptest.NewRecorder()

				s.Handler().ServeHTTP(
					recorder,
					request,
				)

				if recorder.Code != http.StatusOK {
					b.Fatal(recorder.Body.String())
				}
			}

			b.StopTimer()

			b.ReportMetric(
				float64(b.N)/b.Elapsed().Seconds(),
				"requests/sec",
			)
		})
	}
}

func BenchmarkHTTPHandlerParallel(b *testing.B) {
	s := loadBenchmarkServer(b)

	for _, exact := range []bool{true, false} {
		b.Run(
			fmt.Sprintf("ExactCount=%t", exact),
			func(b *testing.B) {
				queries := []string{
					"new+york",
					"market",
					"stock+market",
					"united+states",
					"technology",
				}

				paths := make([]string, len(queries))

				for i, query := range queries {
					paths[i] = fmt.Sprintf(
						"/search?q=%s&mode=or&exact_count=%t",
						query,
						exact,
					)
				}

				b.ReportAllocs()
				b.ResetTimer()

				b.RunParallel(func(pb *testing.PB) {
					requests := make(
						[]*http.Request,
						len(paths),
					)

					for i, path := range paths {
						requests[i] = httptest.NewRequest(
							http.MethodGet,
							path,
							nil,
						)
					}

					i := 0

					for pb.Next() {
						request := requests[i%len(requests)]
						i++

						recorder := httptest.NewRecorder()

						s.Handler().ServeHTTP(
							recorder,
							request,
						)

						if recorder.Code != http.StatusOK {
							b.Error(recorder.Body.String())
							return
						}
					}
				})

				b.StopTimer()

				b.ReportMetric(
					float64(b.N)/b.Elapsed().Seconds(),
					"requests/sec",
				)
			},
		)
	}
}
