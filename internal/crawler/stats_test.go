package crawler

import (
	"math"
	"sync"
	"testing"
	"time"
)

func TestStatsInitialization(t *testing.T) {
	stats := NewAtomicCrawlStats()
	snapshot := stats.Snapshot()

	if snapshot.StartedAt.IsZero() {
		t.Fatal("missing start timestamp")
	}

	if !snapshot.FinishedAt.IsZero() {
		t.Fatal("crawl should not be finished")
	}

	if snapshot.Attempted != 0 ||
		snapshot.Downloaded != 0 ||
		snapshot.Stored != 0 ||
		snapshot.Bytes != 0 {
		t.Fatal("counters must start at zero")
	}
}

func TestStatsCounters(t *testing.T) {
	stats := NewAtomicCrawlStats()

	stats.UpdateDiscovered(100)
	stats.IncAttempted()
	stats.RecordDownload(2048)
	stats.IncStored()
	stats.IncDuplicates()
	stats.IncBlocked()
	stats.IncFailed()
	stats.IncEmptyPages()

	s := stats.Snapshot()

	if s.Discovered != 100 ||
		s.Attempted != 1 ||
		s.Downloaded != 1 ||
		s.Stored != 1 ||
		s.Duplicates != 1 ||
		s.Blocked != 1 ||
		s.Failed != 1 ||
		s.EmptyPages != 1 ||
		s.Bytes != 2048 {
		t.Fatalf("incorrect counters: %+v", s)
	}
}

func TestStatsConcurrentCounters(t *testing.T) {
	stats := NewAtomicCrawlStats()

	const workers = 32
	const iterations = 1000
	const bodySize = 1024

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				stats.IncAttempted()
				stats.RecordDownload(bodySize)
				stats.IncStored()
			}
		}()
	}

	wg.Wait()

	stats.Finish()

	snapshot := stats.Snapshot()

	expected := workers * iterations

	if snapshot.Attempted != expected {
		t.Fatalf(
			"expected %d attempts, got %d",
			expected,
			snapshot.Attempted,
		)
	}

	if snapshot.Downloaded != expected {
		t.Fatal("incorrect download count")
	}

	if snapshot.Stored != expected {
		t.Fatal("incorrect stored count")
	}

	if snapshot.Bytes != int64(expected*bodySize) {
		t.Fatal("incorrect downloaded byte count")
	}

	t.Logf(
		"%d workers recorded %d downloads",
		workers,
		snapshot.Downloaded,
	)
}

func TestStatsDiscoveredMonotonic(t *testing.T) {
	stats := NewAtomicCrawlStats()

	stats.UpdateDiscovered(100)
	stats.UpdateDiscovered(50)
	stats.UpdateDiscovered(200)
	stats.UpdateDiscovered(150)

	if stats.Snapshot().Discovered != 200 {
		t.Fatal("discovered count decreased")
	}
}

func TestStatsConcurrentDiscovered(t *testing.T) {
	stats := NewAtomicCrawlStats()

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 1; j <= iterations; j++ {
				value := id*iterations + j

				stats.UpdateDiscovered(value)
			}
		}(i)
	}

	wg.Wait()

	expected := workers * iterations

	if stats.Snapshot().Discovered != expected {
		t.Fatalf(
			"expected %d discovered URLs, got %d",
			expected,
			stats.Snapshot().Discovered,
		)
	}
}

func TestStatsSnapshotIsolation(t *testing.T) {
	stats := NewAtomicCrawlStats()

	stats.IncStored()

	first := stats.Snapshot()

	stats.IncStored()
	stats.IncStored()

	second := stats.Snapshot()

	if first.Stored != 1 {
		t.Fatal("previous snapshot was modified")
	}

	if second.Stored != 3 {
		t.Fatal("incorrect current snapshot")
	}
}

func TestStatsConcurrentSnapshots(t *testing.T) {
	stats := NewAtomicCrawlStats()

	const iterations = 10000

	var wg sync.WaitGroup

	wg.Add(2)

	go func() {
		defer wg.Done()

		for i := 0; i < iterations; i++ {
			stats.IncAttempted()
			stats.RecordDownload(100)
			stats.IncStored()
		}
	}()

	go func() {
		defer wg.Done()

		lastStored := 0

		for i := 0; i < iterations; i++ {
			snapshot := stats.Snapshot()

			if snapshot.Stored < lastStored {
				t.Error("stored count decreased")
			}

			lastStored = snapshot.Stored
		}
	}()

	wg.Wait()

	if stats.Stored() != iterations {
		t.Fatal("incorrect final stored count")
	}
}

func TestStatsThroughput(t *testing.T) {
	start := time.Now()

	stats := CrawlStats{
		Stored:     1000,
		StartedAt:  start,
		FinishedAt: start.Add(10 * time.Second),
	}

	if stats.Duration() != 10*time.Second {
		t.Fatal("incorrect duration")
	}

	expected := 100.0

	if math.Abs(
		stats.PagesPerSecond()-expected,
	) > 0.000001 {
		t.Fatal("incorrect throughput")
	}
}

func TestStatsZeroDuration(t *testing.T) {
	stats := CrawlStats{}

	if stats.Duration() != 0 {
		t.Fatal("expected zero duration")
	}

	if stats.PagesPerSecond() != 0 {
		t.Fatal("expected zero throughput")
	}
}

func TestStatsFinish(t *testing.T) {
	stats := NewAtomicCrawlStats()

	stats.Finish()

	first := stats.Snapshot()

	if first.FinishedAt.IsZero() {
		t.Fatal("missing finish timestamp")
	}

	if first.FinishedAt.Before(first.StartedAt) {
		t.Fatal("invalid finish timestamp")
	}

	stats.Finish()

	second := stats.Snapshot()

	if !first.FinishedAt.Equal(second.FinishedAt) {
		t.Fatal("finish timestamp changed")
	}
}

func TestStatsConcurrentFinish(t *testing.T) {
	stats := NewAtomicCrawlStats()

	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			stats.Finish()
			stats.Snapshot()
		}()
	}

	wg.Wait()

	snapshot := stats.Snapshot()

	if snapshot.FinishedAt.IsZero() {
		t.Fatal("crawl was not finalized")
	}
}

func TestStatsCancelled(t *testing.T) {
	stats := NewAtomicCrawlStats()

	stats.IncCancelled()
	stats.IncCancelled()

	if stats.Snapshot().Cancelled != 2 {
		t.Fatal("incorrect cancellation count")
	}
}
