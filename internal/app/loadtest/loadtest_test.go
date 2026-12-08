package loadtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	if cfg.Workers != 100 {
		t.Fatal("incorrect default worker count")
	}

	if len(cfg.Queries) != 8 {
		t.Fatal("incorrect default workload")
	}
}

func TestInvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
	}{
		{
			"URL",
			func(c *Config) {
				c.BaseURL = "invalid"
			},
		},
		{
			"Workers",
			func(c *Config) {
				c.Workers = 0
			},
		},
		{
			"Duration",
			func(c *Config) {
				c.Duration = 0
			},
		},
		{
			"Warmup",
			func(c *Config) {
				c.Warmup = -time.Second
			},
		},
		{
			"Timeout",
			func(c *Config) {
				c.RequestTimeout = 0
			},
		},
		{
			"Queries",
			func(c *Config) {
				c.Queries = nil
			},
		},
		{
			"EmptyQuery",
			func(c *Config) {
				c.Queries = []string{" "}
			},
		},
		{
			"Mode",
			func(c *Config) {
				c.Mode = "invalid"
			},
		},
		{
			"Rank",
			func(c *Config) {
				c.Rank = "invalid"
			},
		},
		{
			"Strategy",
			func(c *Config) {
				c.Strategy = "invalid"
			},
		},
		{
			"Pruning",
			func(c *Config) {
				c.Strategy = "wand"
			},
		},
		{
			"Limit",
			func(c *Config) {
				c.Limit = 0
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.change(&cfg)

			if err := cfg.Validate(); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestRequestURLs(t *testing.T) {
	cfg := DefaultConfig()

	cfg.Queries = []string{
		"new york",
		"stock & market",
	}

	urls := cfg.RequestURLs()

	if len(urls) != 2 {
		t.Fatal("incorrect URL count")
	}

	for i, address := range urls {
		parsed, err := url.Parse(address)

		if err != nil {
			t.Fatal(err)
		}

		if parsed.Path != "/search" {
			t.Fatal("incorrect endpoint")
		}

		params := parsed.Query()

		if params.Get("q") != cfg.Queries[i] {
			t.Fatal("incorrect query encoding")
		}

		if params.Get("mode") != "and" {
			t.Fatal("incorrect query mode")
		}

		if params.Get("exact_count") != "true" {
			t.Fatal("incorrect exact-count option")
		}
	}
}

func TestLatencyStatistics(t *testing.T) {
	samples := make([]time.Duration, 100)

	for i := range samples {
		samples[i] = time.Duration(100-i) * time.Millisecond
	}

	result := summarizeLatency(samples)

	if result.Samples != 100 ||
		result.MinMS != 1 ||
		result.MeanMS != 50.5 ||
		result.P50MS != 50 ||
		result.P90MS != 90 ||
		result.P95MS != 95 ||
		result.P99MS != 99 ||
		result.P999MS != 100 ||
		result.MaxMS != 100 {
		t.Fatalf("incorrect statistics: %+v", result)
	}
}

func TestEmptyLatencyStatistics(t *testing.T) {
	result := summarizeLatency(nil)

	if result != (LatencyStats{}) {
		t.Fatalf("unexpected statistics: %+v", result)
	}
}

func TestMergeStats(t *testing.T) {
	workers := []workerStats{
		{
			requests:      100,
			successful:    90,
			responseBytes: 10000,
			statusCodes: map[int]uint64{
				200: 90,
				503: 10,
			},
			latencies: []time.Duration{
				time.Millisecond,
			},
		},
		{
			requests:        100,
			successful:      80,
			transportErrors: 5,
			timeouts:        5,
			responseBytes:   20000,
			statusCodes: map[int]uint64{
				200: 80,
				504: 15,
			},
			latencies: []time.Duration{
				2 * time.Millisecond,
			},
		},
	}

	result := mergeStats(
		DefaultConfig(),
		time.Now(),
		2*time.Second,
		workers,
	)

	if result.Requests != 200 ||
		result.Successful != 170 ||
		result.Failed != 30 ||
		result.RequestsPerSec != 100 ||
		result.SuccessfulPerSec != 85 ||
		result.ErrorRate != 15 ||
		result.Overloaded != 10 ||
		result.ServerTimeouts != 15 ||
		result.ClientTimeouts != 5 ||
		result.TransportErrors != 5 ||
		result.ResponseBytes != 30000 {
		t.Fatalf("incorrect merged statistics: %+v", result)
	}
}

func TestExecuteRequestStatuses(t *testing.T) {
	for _, status := range []int{
		http.StatusOK,
		http.StatusBadRequest,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	} {
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(status)
					_, _ = w.Write([]byte("{}"))
				},
			),
		)

		client := newHTTPClient(DefaultConfig())

		stats := workerStats{
			statusCodes: make(map[int]uint64),
		}

		executeRequest(
			client,
			server.URL,
			&stats,
			true,
		)

		client.CloseIdleConnections()
		server.Close()

		if stats.requests != 1 ||
			stats.statusCodes[status] != 1 ||
			stats.responseBytes != 2 {
			t.Fatalf("incorrect request statistics: %+v", stats)
		}

		if status == http.StatusOK {
			if stats.successful != 1 ||
				len(stats.latencies) != 1 {
				t.Fatal("successful request not recorded")
			}
		} else {
			if stats.successful != 0 ||
				len(stats.latencies) != 0 {
				t.Fatal("failed request recorded as successful")
			}
		}
	}
}

func TestExecuteRequestTimeout(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
		),
	)

	defer server.Close()

	cfg := DefaultConfig()
	cfg.RequestTimeout = 50 * time.Millisecond

	client := newHTTPClient(cfg)

	defer client.CloseIdleConnections()

	stats := workerStats{
		statusCodes: make(map[int]uint64),
	}

	executeRequest(
		client,
		server.URL,
		&stats,
		true,
	)

	if stats.requests != 1 ||
		stats.successful != 0 ||
		stats.transportErrors != 1 ||
		stats.timeouts != 1 {
		t.Fatalf("incorrect timeout statistics: %+v", stats)
	}
}

func TestRunIntegration(t *testing.T) {
	var requests atomic.Uint64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)

				if r.URL.Path != "/search" {
					w.WriteHeader(http.StatusNotFound)
					return
				}

				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				_, _ = w.Write(
					[]byte(`{"results":[]}`),
				)
			},
		),
	)

	defer server.Close()

	cfg := DefaultConfig()

	cfg.BaseURL = server.URL
	cfg.Workers = 4
	cfg.Warmup = 50 * time.Millisecond
	cfg.Duration = 200 * time.Millisecond

	result, err := Run(cfg)

	if err != nil {
		t.Fatal(err)
	}

	if result.Requests == 0 {
		t.Fatal("no requests executed")
	}

	if result.Successful != result.Requests ||
		result.Failed != 0 ||
		result.TransportErrors != 0 {
		t.Fatalf("unexpected request failures: %+v", result)
	}

	if uint64(result.Latency.Samples) != result.Successful {
		t.Fatal("latency sample count mismatch")
	}

	if requests.Load() <= result.Requests {
		t.Fatal("warmup and preflight requests not excluded")
	}

	if result.ElapsedSeconds < cfg.Duration.Seconds() {
		t.Fatal("benchmark ended prematurely")
	}
}

func TestRunUnavailableTarget(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(
					http.StatusServiceUnavailable,
				)
			},
		),
	)

	defer server.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = server.URL

	if _, err := Run(cfg); err == nil {
		t.Fatal("expected unavailable target error")
	}
}

func TestPrintReport(t *testing.T) {
	result := Result{
		Config:           DefaultConfig(),
		Requests:         100,
		Successful:       100,
		RequestsPerSec:   1000,
		SuccessfulPerSec: 1000,
		StatusCodes: map[int]uint64{
			200: 100,
		},
		Latency: LatencyStats{
			Samples: 100,
			P99MS:   2,
		},
	}

	var buffer bytes.Buffer

	PrintReport(&buffer, result)

	output := buffer.String()

	for _, expected := range []string{
		"SEARCHGO NETWORK BENCHMARK",
		"Successful/sec",
		"P99:",
		"HTTP 200:",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("missing report field: %s", expected)
		}
	}
}

func TestSaveJSON(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"reports",
		"result.json",
	)

	result := Result{
		Config:     DefaultConfig(),
		Requests:   100,
		Successful: 100,
		StatusCodes: map[int]uint64{
			200: 100,
		},
	}

	if err := SaveJSON(path, result); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	var decoded Result

	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.Requests != 100 ||
		decoded.Successful != 100 ||
		decoded.StatusCodes[200] != 100 {
		t.Fatal("incorrect saved report")
	}
}
