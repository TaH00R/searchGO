package loadtest

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func PrintReport(w io.Writer, result Result) {
	line := strings.Repeat("=", 60)

	fmt.Fprintln(w)
	fmt.Fprintln(w, line)
	fmt.Fprintln(w, "                 SEARCHGO NETWORK BENCHMARK")
	fmt.Fprintln(w, line)

	fmt.Fprintf(w, "Target:               %s\n", result.Config.BaseURL)
	fmt.Fprintf(w, "Workers:              %d\n", result.Config.Workers)
	fmt.Fprintf(w, "Duration:             %.3f s\n", result.ElapsedSeconds)
	fmt.Fprintf(w, "Warmup:               %s\n", result.Config.Warmup)
	fmt.Fprintf(w, "Mode:                 %s\n", result.Config.Mode)
	fmt.Fprintf(w, "Ranking:              %s\n", result.Config.Rank)
	fmt.Fprintf(w, "Strategy:             %s\n", result.Config.Strategy)
	fmt.Fprintf(w, "Exact count:          %t\n", result.Config.ExactCount)
	fmt.Fprintf(w, "Keep-alive:           %t\n", result.Config.KeepAlive)
	fmt.Fprintf(w, "Result limit:         %d\n", result.Config.Limit)
	fmt.Fprintf(w, "Workload queries:     %d\n", len(result.Config.Queries))

	fmt.Fprintln(w, line)
	fmt.Fprintln(w, "THROUGHPUT")
	fmt.Fprintln(w, line)

	fmt.Fprintf(w, "Total requests:       %d\n", result.Requests)
	fmt.Fprintf(w, "Successful:           %d\n", result.Successful)
	fmt.Fprintf(w, "Failed:               %d\n", result.Failed)
	fmt.Fprintf(w, "Requests/sec:         %.2f\n", result.RequestsPerSec)
	fmt.Fprintf(w, "Successful/sec:       %.2f\n", result.SuccessfulPerSec)
	fmt.Fprintf(w, "Error rate:           %.4f%%\n", result.ErrorRate)
	fmt.Fprintf(w, "Response data:        %.2f MB\n", float64(result.ResponseBytes)/1_000_000)
	fmt.Fprintf(w, "Transfer rate:        %.2f MB/s\n", result.MegabytesPerSec)

	fmt.Fprintln(w, line)
	fmt.Fprintln(w, "SUCCESSFUL REQUEST LATENCY")
	fmt.Fprintln(w, line)

	if result.Latency.Samples == 0 {
		fmt.Fprintln(w, "No successful requests")
	} else {
		fmt.Fprintf(w, "Samples:              %d\n", result.Latency.Samples)
		fmt.Fprintf(w, "Minimum:              %.4f ms\n", result.Latency.MinMS)
		fmt.Fprintf(w, "Mean:                 %.4f ms\n", result.Latency.MeanMS)
		fmt.Fprintf(w, "P50:                  %.4f ms\n", result.Latency.P50MS)
		fmt.Fprintf(w, "P90:                  %.4f ms\n", result.Latency.P90MS)
		fmt.Fprintf(w, "P95:                  %.4f ms\n", result.Latency.P95MS)
		fmt.Fprintf(w, "P99:                  %.4f ms\n", result.Latency.P99MS)
		fmt.Fprintf(w, "P99.9:                %.4f ms\n", result.Latency.P999MS)
		fmt.Fprintf(w, "Maximum:              %.4f ms\n", result.Latency.MaxMS)
	}

	fmt.Fprintln(w, line)
	fmt.Fprintln(w, "ERROR DISTRIBUTION")
	fmt.Fprintln(w, line)

	fmt.Fprintf(w, "Transport errors:     %d\n", result.TransportErrors)
	fmt.Fprintf(w, "Client timeouts:      %d\n", result.ClientTimeouts)
	fmt.Fprintf(w, "Server timeouts:      %d\n", result.ServerTimeouts)
	fmt.Fprintf(w, "HTTP 503 responses:   %d\n", result.Overloaded)

	statuses := make([]int, 0, len(result.StatusCodes))

	for status := range result.StatusCodes {
		statuses = append(statuses, status)
	}

	sort.Ints(statuses)

	for _, status := range statuses {
		fmt.Fprintf(
			w,
			"HTTP %-3d:             %d\n",
			status,
			result.StatusCodes[status],
		)
	}

	fmt.Fprintln(w, line)
}

func SaveJSON(path string, result Result) error {
	data, err := json.MarshalIndent(result, "", "  ")

	if err != nil {
		return err
	}

	directory := filepath.Dir(path)

	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}

	return os.WriteFile(
		path,
		append(data, '\n'),
		0644,
	)
}
