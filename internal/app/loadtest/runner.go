package loadtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

func newHTTPClient(cfg Config) *http.Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   cfg.RequestTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,

		MaxIdleConns:        cfg.Workers,
		MaxIdleConnsPerHost: cfg.Workers,
		MaxConnsPerHost:     cfg.Workers,

		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   cfg.RequestTimeout,
		ResponseHeaderTimeout: cfg.RequestTimeout,

		DisableKeepAlives:  !cfg.KeepAlive,
		DisableCompression: true,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   cfg.RequestTimeout,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var networkError net.Error

	return errors.As(err, &networkError) &&
		networkError.Timeout()
}

func executeRequest(
	client *http.Client,
	address string,
	stats *workerStats,
	collect bool,
) {
	started := time.Now()

	response, err := client.Get(address)

	if err != nil {
		if collect {
			stats.requests++
			stats.transportErrors++

			if isTimeout(err) {
				stats.timeouts++
			}
		}

		return
	}

	n, readErr := io.Copy(io.Discard, response.Body)

	closeErr := response.Body.Close()

	elapsed := time.Since(started)

	if !collect {
		return
	}

	stats.requests++
	stats.statusCodes[response.StatusCode]++
	stats.responseBytes += uint64(n)

	if readErr != nil || closeErr != nil {
		stats.transportErrors++

		if isTimeout(readErr) || isTimeout(closeErr) {
			stats.timeouts++
		}

		return
	}

	if response.StatusCode == http.StatusOK {
		stats.successful++
		stats.latencies = append(stats.latencies, elapsed)
	}
}

func runWorker(
	id int,
	client *http.Client,
	urls []string,
	deadline time.Time,
	collect bool,
) workerStats {
	stats := workerStats{
		statusCodes: make(map[int]uint64),
	}

	if collect {
		stats.latencies = make([]time.Duration, 0, 4096)
	}

	queryIndex := id % len(urls)

	for time.Now().Before(deadline) {
		executeRequest(
			client,
			urls[queryIndex],
			&stats,
			collect,
		)

		queryIndex++

		if queryIndex == len(urls) {
			queryIndex = 0
		}
	}

	return stats
}

func runPhase(
	cfg Config,
	client *http.Client,
	urls []string,
	duration time.Duration,
	collect bool,
) ([]workerStats, time.Time, time.Duration) {
	results := make([]workerStats, cfg.Workers)

	var ready sync.WaitGroup
	var workers sync.WaitGroup

	ready.Add(cfg.Workers)
	workers.Add(cfg.Workers)

	start := make(chan struct{})

	var deadline time.Time

	for id := 0; id < cfg.Workers; id++ {
		go func(id int) {
			defer workers.Done()

			ready.Done()
			<-start

			results[id] = runWorker(
				id,
				client,
				urls,
				deadline,
				collect,
			)
		}(id)
	}

	ready.Wait()

	started := time.Now()
	deadline = started.Add(duration)

	close(start)

	workers.Wait()

	elapsed := time.Since(started)

	return results, started, elapsed
}

func verifyTarget(
	client *http.Client,
	address string,
) error {
	response, err := client.Get(address)

	if err != nil {
		return fmt.Errorf("target unavailable: %w", err)
	}

	defer response.Body.Close()

	if _, err := io.Copy(
		io.Discard,
		response.Body,
	); err != nil {
		return fmt.Errorf("failed to read target response: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf(
			"target returned HTTP %d",
			response.StatusCode,
		)
	}

	return nil
}

func Run(cfg Config) (Result, error) {
	if err := cfg.Validate(); err != nil {
		return Result{}, err
	}

	client := newHTTPClient(cfg)

	defer client.CloseIdleConnections()

	urls := cfg.RequestURLs()

	if err := verifyTarget(client, urls[0]); err != nil {
		return Result{}, err
	}

	if cfg.Warmup > 0 {
		runPhase(
			cfg,
			client,
			urls,
			cfg.Warmup,
			false,
		)
	}

	workers, started, elapsed := runPhase(
		cfg,
		client,
		urls,
		cfg.Duration,
		true,
	)

	return mergeStats(
		cfg,
		started,
		elapsed,
		workers,
	), nil
}
