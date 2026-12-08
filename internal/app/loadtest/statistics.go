package loadtest

import (
	"math"
	"sort"
	"time"
)

type workerStats struct {
	requests        uint64
	successful      uint64
	transportErrors uint64
	timeouts        uint64
	responseBytes   uint64
	statusCodes     map[int]uint64
	latencies       []time.Duration
}

type LatencyStats struct {
	Samples int     `json:"samples"`
	MinMS   float64 `json:"min_ms"`
	MeanMS  float64 `json:"mean_ms"`
	P50MS   float64 `json:"p50_ms"`
	P90MS   float64 `json:"p90_ms"`
	P95MS   float64 `json:"p95_ms"`
	P99MS   float64 `json:"p99_ms"`
	P999MS  float64 `json:"p999_ms"`
	MaxMS   float64 `json:"max_ms"`
}

type Result struct {
	Config           Config         `json:"config"`
	StartedAt        time.Time      `json:"started_at"`
	ElapsedSeconds   float64        `json:"elapsed_seconds"`
	Requests         uint64         `json:"requests"`
	Successful       uint64         `json:"successful"`
	Failed           uint64         `json:"failed"`
	TransportErrors  uint64         `json:"transport_errors"`
	ClientTimeouts   uint64         `json:"client_timeouts"`
	ServerTimeouts   uint64         `json:"server_timeouts"`
	Overloaded       uint64         `json:"overloaded"`
	RequestsPerSec   float64        `json:"requests_per_sec"`
	SuccessfulPerSec float64        `json:"successful_per_sec"`
	ErrorRate        float64        `json:"error_rate_percent"`
	ResponseBytes    uint64         `json:"response_bytes"`
	MegabytesPerSec  float64        `json:"megabytes_per_sec"`
	StatusCodes      map[int]uint64 `json:"status_codes"`
	Latency          LatencyStats   `json:"successful_latency"`
}

func percentile(
	samples []time.Duration,
	p float64,
) time.Duration {
	if len(samples) == 0 {
		return 0
	}

	index := int(math.Ceil(
		p/100*float64(len(samples)),
	)) - 1

	index = max(0, min(index, len(samples)-1))

	return samples[index]
}

func milliseconds(value time.Duration) float64 {
	return float64(value) / float64(time.Millisecond)
}

func summarizeLatency(
	samples []time.Duration,
) LatencyStats {
	if len(samples) == 0 {
		return LatencyStats{}
	}

	sort.Slice(samples, func(i, j int) bool {
		return samples[i] < samples[j]
	})

	var total float64

	for _, sample := range samples {
		total += milliseconds(sample)
	}

	return LatencyStats{
		Samples: len(samples),
		MinMS:   milliseconds(samples[0]),
		MeanMS:  total / float64(len(samples)),
		P50MS:   milliseconds(percentile(samples, 50)),
		P90MS:   milliseconds(percentile(samples, 90)),
		P95MS:   milliseconds(percentile(samples, 95)),
		P99MS:   milliseconds(percentile(samples, 99)),
		P999MS:  milliseconds(percentile(samples, 99.9)),
		MaxMS:   milliseconds(samples[len(samples)-1]),
	}
}

func mergeStats(
	cfg Config,
	startedAt time.Time,
	elapsed time.Duration,
	workers []workerStats,
) Result {
	result := Result{
		Config:         cfg,
		StartedAt:      startedAt,
		ElapsedSeconds: elapsed.Seconds(),
		StatusCodes:    make(map[int]uint64),
	}

	totalSamples := 0

	for _, worker := range workers {
		totalSamples += len(worker.latencies)
	}

	samples := make([]time.Duration, 0, totalSamples)

	for _, worker := range workers {
		result.Requests += worker.requests
		result.Successful += worker.successful
		result.TransportErrors += worker.transportErrors
		result.ClientTimeouts += worker.timeouts
		result.ResponseBytes += worker.responseBytes

		for status, count := range worker.statusCodes {
			result.StatusCodes[status] += count
		}

		samples = append(samples, worker.latencies...)
	}

	result.Failed = result.Requests - result.Successful

	result.ServerTimeouts = result.StatusCodes[504]
	result.Overloaded = result.StatusCodes[503]

	if result.ElapsedSeconds > 0 {
		result.RequestsPerSec =
			float64(result.Requests) / result.ElapsedSeconds

		result.SuccessfulPerSec =
			float64(result.Successful) / result.ElapsedSeconds

		result.MegabytesPerSec =
			float64(result.ResponseBytes) /
				1_000_000 /
				result.ElapsedSeconds
	}

	if result.Requests > 0 {
		result.ErrorRate =
			float64(result.Failed) /
				float64(result.Requests) *
				100
	}

	result.Latency = summarizeLatency(samples)

	return result
}
