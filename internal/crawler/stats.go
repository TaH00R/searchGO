package crawler

import (
	"sync"
	"sync/atomic"
	"time"
)

type CrawlStats struct {
	Discovered           int
	Attempted            int
	Downloaded           int
	Stored               int
	Duplicates           int
	Blocked              int
	Failed               int
	EmptyPages           int
	Bytes                int64
	Cancelled            int
	Retried              int
	Redirected           int
	RetryExhausted       int
	TrapRejected         int
	OriginBudgetRejected int
	Recovered            int

	SitemapsFetched  int
	SitemapsFailed   int
	SitemapsBlocked  int
	SitemapsRetried  int
	SitemapURLsAdded int
	StartedAt        time.Time
	FinishedAt       time.Time
}

func (s CrawlStats) Duration() time.Duration {
	if s.StartedAt.IsZero() {
		return 0
	}

	end := s.FinishedAt

	if end.IsZero() {
		end = time.Now()
	}

	return end.Sub(s.StartedAt)
}

func (s CrawlStats) PagesPerSecond() float64 {
	seconds := s.Duration().Seconds()

	if seconds <= 0 {
		return 0
	}

	return float64(s.Stored) / seconds
}

type AtomicCrawlStats struct {
	discovered           atomic.Int64
	attempted            atomic.Int64
	downloaded           atomic.Int64
	stored               atomic.Int64
	duplicates           atomic.Int64
	blocked              atomic.Int64
	failed               atomic.Int64
	emptyPages           atomic.Int64
	bytes                atomic.Int64
	cancelled            atomic.Int64
	retried              atomic.Int64
	redirected           atomic.Int64
	retryExhausted       atomic.Int64
	trapRejected         atomic.Int64
	originBudgetRejected atomic.Int64
	sitemapsFetched      atomic.Int64
	sitemapsFailed       atomic.Int64
	sitemapsBlocked      atomic.Int64
	sitemapsRetried      atomic.Int64
	sitemapURLsAdded     atomic.Int64

	startedAt time.Time

	mu         sync.RWMutex
	finishedAt time.Time
}

func NewAtomicCrawlStats() *AtomicCrawlStats {
	return &AtomicCrawlStats{
		startedAt: time.Now(),
	}
}

func (s *AtomicCrawlStats) RecordSitemapDiscovery(
	result SitemapDiscovery,
	added int,
) {
	s.sitemapsFetched.Add(
		int64(result.SitemapsFetched),
	)

	s.sitemapsFailed.Add(
		int64(result.SitemapsFailed),
	)

	s.sitemapsBlocked.Add(
		int64(result.SitemapsBlocked),
	)

	s.sitemapsRetried.Add(
		int64(result.SitemapsRetried),
	)

	s.sitemapURLsAdded.Add(
		int64(added),
	)
}

func (s *AtomicCrawlStats) IncTrapRejected() {
	s.trapRejected.Add(1)
}

func (s *AtomicCrawlStats) IncOriginBudgetRejected() {
	s.originBudgetRejected.Add(1)
}

func (s *AtomicCrawlStats) IncRetried() {
	s.retried.Add(1)
}

func (s *AtomicCrawlStats) IncRetryExhausted() {
	s.retryExhausted.Add(1)
}

func (s *AtomicCrawlStats) IncCancelled() {
	s.cancelled.Add(1)
}

func (s *AtomicCrawlStats) UpdateDiscovered(n int) {
	value := int64(n)

	for {
		old := s.discovered.Load()

		if value <= old {
			return
		}

		if s.discovered.CompareAndSwap(old, value) {
			return
		}
	}
}

func (s *AtomicCrawlStats) IncAttempted() {
	s.attempted.Add(1)
}

func (s *AtomicCrawlStats) RecordDownload(size int) {
	s.bytes.Add(int64(size))
	s.downloaded.Add(1)
}

func (s *AtomicCrawlStats) IncStored() {
	s.stored.Add(1)
}

func (s *AtomicCrawlStats) IncDuplicates() {
	s.duplicates.Add(1)
}

func (s *AtomicCrawlStats) IncBlocked() {
	s.blocked.Add(1)
}

func (s *AtomicCrawlStats) IncFailed() {
	s.failed.Add(1)
}

func (s *AtomicCrawlStats) IncEmptyPages() {
	s.emptyPages.Add(1)
}

func (s *AtomicCrawlStats) Attempted() int {
	return int(s.attempted.Load())
}

func (s *AtomicCrawlStats) Stored() int {
	return int(s.stored.Load())
}

func (s *AtomicCrawlStats) Downloaded() int {
	return int(s.downloaded.Load())
}

func (s *AtomicCrawlStats) Finish() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.finishedAt.IsZero() {
		s.finishedAt = time.Now()
	}
}

func (s CrawlStats) TotalStored() int {
	return s.Recovered + s.Stored
}

func (s *AtomicCrawlStats) Snapshot() CrawlStats {
	s.mu.RLock()
	finishedAt := s.finishedAt
	s.mu.RUnlock()

	return CrawlStats{
		Discovered:           int(s.discovered.Load()),
		Attempted:            int(s.attempted.Load()),
		Downloaded:           int(s.downloaded.Load()),
		Stored:               int(s.stored.Load()),
		Duplicates:           int(s.duplicates.Load()),
		Blocked:              int(s.blocked.Load()),
		Failed:               int(s.failed.Load()),
		EmptyPages:           int(s.emptyPages.Load()),
		Cancelled:            int(s.cancelled.Load()),
		Bytes:                s.bytes.Load(),
		Retried:              int(s.retried.Load()),
		Redirected:           int(s.redirected.Load()),
		RetryExhausted:       int(s.retryExhausted.Load()),
		TrapRejected:         int(s.trapRejected.Load()),
		OriginBudgetRejected: int(s.originBudgetRejected.Load()),
		SitemapsFetched:      int(s.sitemapsFetched.Load()),
		SitemapsFailed:       int(s.sitemapsFailed.Load()),
		SitemapsBlocked:      int(s.sitemapsBlocked.Load()),
		SitemapsRetried:      int(s.sitemapsRetried.Load()),
		SitemapURLsAdded:     int(s.sitemapURLsAdded.Load()),

		StartedAt:  s.startedAt,
		FinishedAt: finishedAt,
	}
}

func (s *AtomicCrawlStats) IncRedirected() { s.redirected.Add(1) }
