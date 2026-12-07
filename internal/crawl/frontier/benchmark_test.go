package frontier

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func newBenchmarkFrontier(b *testing.B, backend, path string, capacity int) TaskFrontier {
	b.Helper()
	var f TaskFrontier
	var err error
	switch backend {
	case "memory":
		f, err = NewMemoryFrontierAdapter(capacity)
	case "sqlite":
		f, err = NewSQLiteFrontier(context.Background(), path, capacity)
	default:
		b.Fatalf("invalid backend: %s", backend)
	}
	if err != nil {
		b.Fatal(err)
	}
	return f
}
func benchmarkTasks(count int) []CrawlTask {
	tasks := make([]CrawlTask, count)
	for j := range tasks {
		tasks[j] = CrawlTask{URL: fmt.Sprintf("https://example.com/page/%d", j), Origin: "https://example.com", Depth: 1}
	}
	return tasks
}
func benchmarkFrontierInsertion(b *testing.B, backend string, batchSize int) {
	b.StopTimer()
	const total = 1024
	ctx := context.Background()
	tasks := benchmarkTasks(total)
	dir := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()
	for j := 0; j < b.N; j++ {
		f := newBenchmarkFrontier(b, backend, filepath.Join(dir, fmt.Sprintf("insert-%d.db", j)), total)
		b.StartTimer()
		for start := 0; start < total; start += batchSize {
			end := min(start+batchSize, total)
			if batchSize == 1 {
				ok, err := f.Push(ctx, tasks[start])
				if err != nil || !ok {
					b.Fatal("push failed", err)
				}
			} else {
				n, err := f.PushBatch(ctx, tasks[start:end])
				if err != nil || n != end-start {
					b.Fatal("batch failed", err)
				}
			}
		}
		b.StopTimer()
		if err := f.Close(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(total, "tasks/op")
	b.ReportMetric(float64(total)*float64(b.N)/b.Elapsed().Seconds(), "tasks/sec")
}
func BenchmarkFrontierPush(b *testing.B) {
	for _, backend := range []string{"memory", "sqlite"} {
		b.Run(backend, func(b *testing.B) { benchmarkFrontierInsertion(b, backend, 1) })
	}
}
func BenchmarkFrontierPushBatch(b *testing.B) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, size := range []int{16, 64, 256, 1024} {
			b.Run(fmt.Sprintf("%s/batch_%d", backend, size), func(b *testing.B) { benchmarkFrontierInsertion(b, backend, size) })
		}
	}
}
func BenchmarkFrontierLifecycle(b *testing.B) {
	const total = 1024
	ctx := context.Background()
	tasks := benchmarkTasks(total)
	for _, backend := range []string{"memory", "sqlite"} {
		b.Run(backend, func(b *testing.B) {
			b.StopTimer()
			dir := b.TempDir()
			b.ReportAllocs()
			b.ResetTimer()
			for j := 0; j < b.N; j++ {
				f := newBenchmarkFrontier(b, backend, filepath.Join(dir, fmt.Sprintf("lifecycle-%d.db", j)), total)
				n, err := f.PushBatch(ctx, tasks)
				if err != nil || n != total {
					b.Fatal("initial insert failed", err)
				}
				b.StartTimer()
				for k := 0; k < total; k++ {
					task, ok, err := f.Claim(ctx, time.Now(), nil)
					if err != nil || !ok {
						b.Fatal("claim failed", err)
					}
					if err := f.Complete(ctx, task.URL); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				empty, err := f.Empty(ctx)
				if err != nil || !empty {
					b.Fatal("frontier not empty", err)
				}
				if err := f.Close(); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(total, "tasks/op")
			b.ReportMetric(float64(total)*float64(b.N)/b.Elapsed().Seconds(), "tasks/sec")
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(b.N)*total), "ns/task")
		})
	}
}
