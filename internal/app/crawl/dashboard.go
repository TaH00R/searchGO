package crawl

import (
	crawler "search-engine/internal/crawl/engine"
	"search-engine/internal/dashboard"
)

func dashboardSnapshot(engine *crawler.Crawler, backend string, workers, limit int) dashboard.Snapshot {
	s := engine.LiveStats()
	return dashboard.Snapshot{
		State: string(engine.State()), Backend: backend, Workers: workers, Limit: limit,
		Stored: s.Stored, Recovered: s.Recovered, Discovered: s.Discovered, Attempted: s.Attempted,
		Downloaded: s.Downloaded, Duplicates: s.Duplicates, Failed: s.Failed, Blocked: s.Blocked,
		EmptyPages: s.EmptyPages, Cancelled: s.Cancelled, Retried: s.Retried, Redirected: s.Redirected, RetryExhausted: s.RetryExhausted,
		TrapRejected: s.TrapRejected, OriginBudgetRejected: s.OriginBudgetRejected, Bytes: s.Bytes,
		SitemapsFetched: s.SitemapsFetched, SitemapsFailed: s.SitemapsFailed, SitemapsBlocked: s.SitemapsBlocked,
		SitemapsRetried: s.SitemapsRetried, SitemapURLsAdded: s.SitemapURLsAdded,
		ElapsedSeconds: s.Duration().Seconds(), PagesPerSecond: s.PagesPerSecond(),
	}
}
