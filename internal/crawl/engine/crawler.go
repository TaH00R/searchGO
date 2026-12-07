package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	corpus "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	frontierdb "search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
	"search-engine/internal/crawl/sitemap"
	"search-engine/internal/urlutil"
)

type Config struct {
	Seeds                  []string
	AllowedOrigins         []string
	MaxPages               int
	MaxDepth               int
	MaxAttempts            int
	MaxDiscovered          int
	RetryPolicy            *RetryPolicy
	Workers                int
	QueueSize              int
	ProgressInterval       time.Duration
	OnProgress             func(CrawlStats)
	TrapPolicy             *TrapPolicy
	MaxDiscoveredPerOrigin int
	EnableSitemaps         bool
	SitemapPolicy          *sitemap.SitemapPolicy
	SitemapTimeout         time.Duration
	Frontier               frontierdb.TaskFrontier
	Resume                 bool
	ManagedCorpus          bool
}

type Crawler struct {
	config             Config
	fetcher            *fetch.Fetcher
	robots             *robotrules.RobotsManager
	frontier           frontierdb.TaskFrontier
	storage            *corpus.Storage
	durableFrontier    bool
	recoveredDocuments int
	retryPolicy        RetryPolicy
	allowedOrigins     map[string]struct{}
	blockedOrigins     map[string]struct{}
	originCooldowns    map[string]time.Time
	started            atomic.Bool
	trapPolicy         TrapPolicy
	originDiscovered   map[string]int
	sitemapPolicy      sitemap.SitemapPolicy
	lifecycle          *Lifecycle
	liveStats          atomic.Pointer[AtomicCrawlStats]
}

func (c *Crawler) LiveStats() CrawlStats {
	snapshot := CrawlStats{Recovered: c.recoveredDocuments}
	if stats := c.liveStats.Load(); stats != nil {
		snapshot = stats.Snapshot()
		snapshot.Recovered = c.recoveredDocuments
	}
	return snapshot
}

func (c *Crawler) State() LifecycleState {
	return c.lifecycle.State()
}

func (c *Crawler) Pause() error {
	return c.lifecycle.Pause()
}

func (c *Crawler) Resume() error {
	return c.lifecycle.Resume()
}

func (c *Crawler) Stop() error {
	return c.lifecycle.Stop()
}

func (c *Crawler) ObserveState() (
	LifecycleState,
	<-chan struct{},
) {
	return c.lifecycle.Observe()
}

func (c *Crawler) InScope(targetURL string) bool {
	origin, err := urlutil.Origin(targetURL)
	if err != nil {
		return false
	}
	_, exists := c.allowedOrigins[origin]
	return exists
}

func NewCrawler(config Config, fetcher *fetch.Fetcher, robots *robotrules.RobotsManager, storage *corpus.Storage) (*Crawler, error) {
	if fetcher == nil || robots == nil || storage == nil {
		return nil, fmt.Errorf("invalid crawler dependencies")
	}
	if len(config.Seeds) == 0 {
		return nil, fmt.Errorf("no seed URLs provided")
	}
	if config.MaxPages <= 0 || config.MaxDepth < 0 || config.MaxAttempts <= 0 || config.MaxDiscovered <= 0 {
		return nil, fmt.Errorf("invalid crawl limits")
	}
	if config.ProgressInterval < 0 {
		return nil, fmt.Errorf("progress interval cannot be negative")
	}
	if config.Workers < 0 || config.QueueSize < 0 {
		return nil, fmt.Errorf("invalid worker configuration")
	}
	if config.Workers == 0 {
		config.Workers = 8
	}
	if config.QueueSize == 0 {
		config.QueueSize = config.Workers * 2
	}
	if config.QueueSize < config.Workers {
		config.QueueSize = config.Workers
	}
	policy := DefaultRetryPolicy()
	if config.RetryPolicy != nil {
		policy = *config.RetryPolicy
	}
	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf("invalid retry policy: %w", err)
	}
	trapPolicy := DefaultTrapPolicy()
	if config.TrapPolicy != nil {
		trapPolicy = *config.TrapPolicy
	}
	if err := trapPolicy.Validate(); err != nil {
		return nil, err
	}
	if config.MaxDiscoveredPerOrigin < 0 {
		return nil, fmt.Errorf("per-origin discovery limit cannot be negative")
	}
	if config.SitemapTimeout < 0 {
		return nil, fmt.Errorf("sitemap timeout cannot be negative")
	}
	if config.SitemapTimeout == 0 {
		config.SitemapTimeout = 30 * time.Second
	}
	sitemapPolicy := sitemap.DefaultSitemapPolicy()
	if config.SitemapPolicy != nil {
		sitemapPolicy = *config.SitemapPolicy
	}
	if err := sitemapPolicy.Validate(); err != nil {
		return nil, fmt.Errorf("invalid sitemap policy: %w", err)
	}
	frontier := config.Frontier
	if frontier == nil {
		memory, err := frontierdb.NewMemoryFrontierAdapter(config.MaxDiscovered)
		if err != nil {
			return nil, err
		}
		frontier = memory
	}
	if frontier.Capacity() != config.MaxDiscovered {
		return nil, fmt.Errorf("frontier capacity does not match crawl configuration")
	}
	_, durable := frontier.(*frontierdb.SQLiteFrontier)
	if config.ManagedCorpus && !durable {
		return nil, fmt.Errorf("managed corpus requires SQLite")
	}
	if config.Resume && (!durable || !config.ManagedCorpus) {
		return nil, fmt.Errorf("resume requires a managed SQLite corpus")
	}
	ctx := context.Background()
	discovered, err := frontier.Discovered(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading frontier state: %w", err)
	}
	if !config.Resume && discovered != 0 {
		return nil, fmt.Errorf("existing frontier requires resume mode")
	}
	if !config.Resume && storage.Count() != 0 {
		return nil, fmt.Errorf("fresh crawl requires empty document storage")
	}
	if storage.Count() > uint64(config.MaxPages) {
		return nil, fmt.Errorf("document limit is below recovered document count")
	}
	c := &Crawler{
		config: config, fetcher: fetcher, robots: robots, storage: storage, frontier: frontier,
		durableFrontier: durable, recoveredDocuments: int(storage.Count()), retryPolicy: policy,
		allowedOrigins: make(map[string]struct{}), blockedOrigins: make(map[string]struct{}),
		originCooldowns: make(map[string]time.Time), trapPolicy: trapPolicy,
		originDiscovered: make(map[string]int), sitemapPolicy: sitemapPolicy,
		lifecycle: NewLifecycle(),
	}
	origins := config.AllowedOrigins
	if len(origins) == 0 {
		origins = config.Seeds
	}
	for _, raw := range origins {
		origin, err := urlutil.Origin(raw)
		if err != nil {
			return nil, err
		}
		c.allowedOrigins[origin] = struct{}{}
	}

	if config.Resume {
		for origin := range c.allowedOrigins {
			count, err := frontier.OriginDiscovered(ctx, origin)
			if err != nil {
				return nil, err
			}
			c.originDiscovered[origin] = count
		}
		return c, nil
	}

	seedTasks := make([]frontierdb.CrawlTask, 0, len(config.Seeds))
	seenSeeds := make(map[string]struct{})
	seedOriginCounts := make(map[string]int)
	for _, seed := range config.Seeds {
		normalized, err := urlutil.NormalizeURL(seed)
		if err != nil {
			return nil, err
		}
		origin, err := urlutil.NormalizedOrigin(normalized)
		if err != nil {
			return nil, err
		}
		if _, allowed := c.allowedOrigins[origin]; !allowed {
			return nil, fmt.Errorf("seed outside crawl scope: %s", normalized)
		}
		if _, exists := seenSeeds[normalized]; exists {
			continue
		}
		if reason := c.trapPolicy.Detect(normalized); reason != TrapNone {
			return nil, fmt.Errorf("seed rejected by trap policy: %s (%s)", normalized, reason)
		}
		if config.MaxDiscoveredPerOrigin > 0 && seedOriginCounts[origin] >= config.MaxDiscoveredPerOrigin {
			return nil, fmt.Errorf("seed URLs exceed discovery budget for %s", origin)
		}
		if len(seedTasks) >= config.MaxDiscovered {
			return nil, fmt.Errorf("too many seed URLs")
		}
		seedTasks = append(seedTasks, frontierdb.CrawlTask{URL: normalized, Depth: 0, Origin: origin})
		seenSeeds[normalized] = struct{}{}
		seedOriginCounts[origin]++
	}
	inserted, err := frontier.PushBatch(ctx, seedTasks)
	if err != nil {
		return nil, fmt.Errorf("scheduling seed URLs: %w", err)
	}
	if inserted != len(seedTasks) {
		return nil, fmt.Errorf("unable to schedule all seed URLs")
	}
	for origin, count := range seedOriginCounts {
		c.originDiscovered[origin] = count
	}
	return c, nil
}

func (c *Crawler) applyOriginCooldown(result CrawlResult, now time.Time) {
	var statusErr *fetch.HTTPStatusError
	if !errors.As(result.Err, &statusErr) {
		return
	}
	switch statusErr.StatusCode {
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
	default:
		return
	}
	delay := c.retryPolicy.Backoff(result.Task.Retries)
	if serverDelay, valid := ParseRetryAfter(statusErr.RetryAfter, now); valid {
		delay = max(delay, serverDelay)
	}
	until := now.Add(delay)
	if until.After(c.originCooldowns[result.Task.Origin]) {
		c.originCooldowns[result.Task.Origin] = until
	}
}

func (c *Crawler) taskReadyAt(task frontierdb.CrawlTask) time.Time {
	if _, blocked := c.blockedOrigins[task.Origin]; blocked {
		return time.Time{}
	}
	readyAt := task.RetryAt
	if cooldown := c.originCooldowns[task.Origin]; cooldown.After(readyAt) {
		readyAt = cooldown
	}
	return readyAt
}

func (c *Crawler) tryRetry(ctx context.Context, result CrawlResult, stats *AtomicCrawlStats) (bool, error) {
	if result.Status != StatusFailed || result.Downloaded || result.BlockOrigin {
		return false, nil
	}
	now := time.Now()
	c.applyOriginCooldown(result, now)
	decision := c.retryPolicy.Decide(ctx, result.Err, result.Task.Retries, now)
	if !decision.ShouldRetry {
		if ctx.Err() == nil && !c.retryPolicy.CanRetry(result.Task.Retries) {
			var statusErr *fetch.HTTPStatusError
			retryable := IsRetryableError(ctx, result.Err)
			if errors.As(result.Err, &statusErr) {
				retryable = IsRetryableStatus(statusErr.StatusCode)
			}
			if retryable {
				stats.IncRetryExhausted()
			}
		}
		return false, nil
	}
	if stats.Attempted() >= c.config.MaxAttempts {
		return false, nil
	}
	task := result.Task
	task.RetryAt = now.Add(decision.Delay)
	if cooldown := c.originCooldowns[task.Origin]; cooldown.After(task.RetryAt) {
		task.RetryAt = cooldown
	}
	if err := c.frontier.ScheduleRetry(ctx, task.URL, task.RetryAt, result.Err); err != nil {
		return false, fmt.Errorf("scheduling retry: %w", err)
	}
	stats.IncRetried()
	log.Printf("[RETRY %d/%d] %s | ready at %s", task.Retries+1, c.retryPolicy.MaxRetries, task.URL, task.RetryAt.Format(time.RFC3339))
	return true, nil
}

func (c *Crawler) discoverLinks(
	ctx context.Context,
	links []string,
	depth int,
	stats *AtomicCrawlStats,
) error {
	if depth > c.config.MaxDepth || len(links) == 0 {
		return nil
	}

	discovered, err := c.frontier.Discovered(ctx)

	if err != nil {
		return err
	}

	remaining := c.config.MaxDiscovered - discovered

	if remaining <= 0 {
		return nil
	}

	const batchSize = 128

	type candidate struct {
		url    string
		origin string
	}

	candidates := make([]candidate, 0, frontierdb.MaxSeenBatchSize)
	urls := make([]string, 0, frontierdb.MaxSeenBatchSize)

	localSeen := make(map[string]struct{})

	tasks := make([]frontierdb.CrawlTask, 0, batchSize)

	originReservations := make(map[string]int)

	flushTasks := func() error {
		if len(tasks) == 0 {
			return nil
		}

		inserted, err := c.frontier.PushBatch(
			ctx,
			tasks,
		)

		if err != nil {
			return fmt.Errorf(
				"inserting discovered URL batch: %w",
				err,
			)
		}

		if inserted != len(tasks) {
			return fmt.Errorf(
				"unexpected batch insertion count: got %d, expected %d",
				inserted,
				len(tasks),
			)
		}

		for origin, count := range originReservations {
			c.originDiscovered[origin] += count
		}

		discovered += inserted
		remaining -= inserted

		stats.UpdateDiscovered(discovered)

		tasks = tasks[:0]

		clear(originReservations)

		return nil
	}

	processCandidates := func() error {
		if len(candidates) == 0 {
			return nil
		}

		seen, err := c.seenURLs(ctx, urls)

		if err != nil {
			return fmt.Errorf(
				"checking discovered URL batch: %w",
				err,
			)
		}

		for _, entry := range candidates {
			if err := ctx.Err(); err != nil {
				return err
			}

			if remaining <= 0 {
				break
			}

			if _, exists := seen[entry.url]; exists {
				continue
			}

			if reason := c.trapPolicy.Detect(
				entry.url,
			); reason != TrapNone {

				stats.IncTrapRejected()
				continue
			}

			originCount := c.originDiscovered[entry.origin] +
				originReservations[entry.origin]

			if c.config.MaxDiscoveredPerOrigin > 0 &&
				originCount >= c.config.MaxDiscoveredPerOrigin {

				stats.IncOriginBudgetRejected()
				continue
			}

			tasks = append(tasks, frontierdb.CrawlTask{
				URL:    entry.url,
				Depth:  depth,
				Origin: entry.origin,
			})

			originReservations[entry.origin]++

			if len(tasks) >= batchSize ||
				len(tasks) >= remaining {

				if err := flushTasks(); err != nil {
					return err
				}
			}
		}

		candidates = candidates[:0]
		urls = urls[:0]

		return nil
	}

	for _, link := range links {
		if err := ctx.Err(); err != nil {
			return err
		}

		if remaining <= 0 {
			break
		}

		origin, err := urlutil.NormalizedOrigin(link)

		if err != nil {
			continue
		}

		if _, allowed := c.allowedOrigins[origin]; !allowed {
			continue
		}

		if _, blocked := c.blockedOrigins[origin]; blocked {
			continue
		}

		if _, exists := localSeen[link]; exists {
			continue
		}

		localSeen[link] = struct{}{}

		candidates = append(candidates, candidate{
			url:    link,
			origin: origin,
		})

		urls = append(urls, link)

		if len(candidates) >= frontierdb.MaxSeenBatchSize {
			if err := processCandidates(); err != nil {
				return err
			}
		}
	}

	if remaining > 0 {
		if err := processCandidates(); err != nil {
			return err
		}
	}

	return flushTasks()
}

func (c *Crawler) totalStored(stats *AtomicCrawlStats) int {
	return c.recoveredDocuments + stats.Stored()
}

func (c *Crawler) handleResult(ctx context.Context, result CrawlResult, stats *AtomicCrawlStats) error {
	if result.Downloaded {
		stats.RecordDownload(result.Bytes)
	}
	targetURL := result.Task.URL
	if result.BlockOrigin && result.Task.Origin != "" {
		c.blockedOrigins[result.Task.Origin] = struct{}{}
	}

	if result.Status == StatusSuccess || result.Status == StatusEmpty {
		if err := c.discoverLinks(ctx, result.Links, result.Task.Depth+1, stats); err != nil {
			return err
		}
	}
	switch result.Status {
	case StatusBlocked:
		reason := ""
		if result.Err != nil {
			reason = result.Err.Error()
		}
		if err := c.frontier.Block(ctx, targetURL, reason); err != nil {
			return err
		}
		stats.IncBlocked()
		if result.Err != nil {
			log.Printf("[BLOCKED] %s: %s", targetURL, reason)
		}
	case StatusRedirected:
		if err := c.discoverLinks(ctx, []string{result.RedirectURL}, result.Task.Depth, stats); err != nil {
			return err
		}
		if err := c.frontier.Complete(ctx, targetURL); err != nil {
			return err
		}
		stats.IncRedirected()
		log.Printf("[REDIRECT] %s -> %s", targetURL, result.RedirectURL)
	case StatusFailed:
		if err := c.frontier.Fail(ctx, targetURL, result.Err); err != nil {
			return err
		}
		stats.IncFailed()
		log.Printf("[FAILED] %s: %v", targetURL, result.Err)
	case StatusEmpty:
		if err := c.frontier.Complete(ctx, targetURL); err != nil {
			return err
		}
		stats.IncEmptyPages()
	case StatusCancelled:
		if err := c.frontier.Release(ctx, targetURL); err != nil {
			return err
		}
		stats.IncCancelled()
	case StatusSuccess:
		if result.Document == nil {
			return fmt.Errorf("successful result missing document")
		}
		if c.totalStored(stats) >= c.config.MaxPages {
			return fmt.Errorf("document limit invariant violated")
		}
		if c.config.ManagedCorpus {
			if err := validatePersistentDocument(*result.Document, targetURL, c.storage.Count()+1); err != nil {
				return err
			}
		}
		saved, err := c.storage.Save(*result.Document)
		if err != nil {
			return fmt.Errorf("saving document: %w", err)
		}
		if c.durableFrontier {
			if err := c.storage.Sync(); err != nil {
				return fmt.Errorf("synchronizing document: %w", err)
			}
		}
		if saved && c.config.ManagedCorpus {
			if err := c.frontier.(*frontierdb.SQLiteFrontier).CompleteStored(ctx, targetURL, c.storage.Count(), corpus.ContentHash(result.Document.Text)); err != nil {
				return err
			}
		} else {
			if err := c.frontier.Complete(ctx, targetURL); err != nil {
				return err
			}
		}
		if !saved {
			stats.IncDuplicates()
			return nil
		}
		stats.IncStored()
		log.Printf("[%d/%d] depth=%d | %s", c.totalStored(stats), c.config.MaxPages, result.Task.Depth, result.Document.URL)
	default:
		return fmt.Errorf("unknown crawl result status: %d", result.Status)
	}
	return nil
}

func (c *Crawler) Run(ctx context.Context) (snapshot CrawlStats, err error) {
	if !c.started.CompareAndSwap(false, true) {
		return snapshot, fmt.Errorf("crawler has already been started")
	}
	if err := c.lifecycle.start(); err != nil {
		return snapshot, err
	}

	defer c.lifecycle.finish()

	stats := NewAtomicCrawlStats()
	c.liveStats.Store(stats)

	runCtx, cancel := context.WithCancel(ctx)

	watcherDone := make(chan struct{})

	go func() {
		defer close(watcherDone)

		for {
			state, changed := c.lifecycle.Observe()

			if state == StateStopping {
				cancel()
				return
			}

			select {
			case <-runCtx.Done():
				return

			case <-changed:
			}
		}
	}()

	defer func() {
		cancel()
		<-watcherDone
	}()

	defer func() {
		err = errors.Join(err, c.storage.Flush())
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		discovered, countErr := c.frontier.Discovered(cleanupCtx)
		if countErr != nil {
			err = errors.Join(err, countErr)
		} else {
			stats.UpdateDiscovered(discovered)
		}
		stats.Finish()
		snapshot = stats.Snapshot()
		snapshot.Recovered = c.recoveredDocuments
	}()
	discovered, err := c.frontier.Discovered(runCtx)
	if err != nil {
		return snapshot, err
	}
	stats.UpdateDiscovered(discovered)

	if c.totalStored(stats) >= c.config.MaxPages {
		return snapshot, runCtx.Err()
	}
	if err := c.discoverOriginSitemaps(runCtx, stats); err != nil {
		return snapshot, err
	}
	worker := NewWorker(c.fetcher, c.robots, c.InScope)
	pool, err := NewWorkerPool(runCtx, worker, c.config.Workers, c.config.QueueSize)
	if err != nil {
		return snapshot, err
	}
	activeOrigins := make(map[string]bool)
	outstanding := make(map[string]frontierdb.CrawlTask)

	var group groupCommitBuffer

	groupCommitFailed := false

	flushGroup := func(commitCtx context.Context) error {
		if group.Len() == 0 {
			return nil
		}

		if groupCommitFailed {
			return fmt.Errorf(
				"previous group commit failed",
			)
		}

		groupCommitFailed = true

		if err := c.commitResultGroup(
			commitCtx,
			group.results,
			stats,
		); err != nil {
			return err
		}

		for _, result := range group.results {
			delete(outstanding, result.Task.URL)
		}

		group.Reset()
		groupCommitFailed = false

		return nil
	}

	flushLiveGroup := func() error {
		commitCtx, stop := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

		defer stop()

		return flushGroup(commitCtx)
	}

	defer func() {
		cancel()
		pool.CloseJobs()
		preserveResults := err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if groupCommitFailed {
			preserveResults = false
		}

		if preserveResults && group.Len() > 0 {
			if flushErr := flushGroup(cleanupCtx); flushErr != nil {
				err = errors.Join(err, flushErr)
				preserveResults = false
			}
		}

		for result := range pool.Results() {
			targetURL := result.Task.URL
			if _, exists := outstanding[targetURL]; !exists {
				continue
			}
			if !preserveResults {
				continue
			}
			if resultErr := c.handleResult(cleanupCtx, result, stats); resultErr != nil {
				err = errors.Join(err, resultErr)
				preserveResults = false
				continue
			}
			delete(outstanding, targetURL)
		}
		<-pool.Done()
		releaseCtx, stopRelease := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopRelease()
		for targetURL := range outstanding {
			if releaseErr := c.frontier.Release(releaseCtx, targetURL); releaseErr != nil {
				err = errors.Join(err, releaseErr)
			}
			stats.IncCancelled()
		}
	}()
	var progress <-chan time.Time
	if c.config.ProgressInterval > 0 && c.config.OnProgress != nil {
		ticker := time.NewTicker(c.config.ProgressInterval)
		defer ticker.Stop()
		progress = ticker.C
	}
	for {
		if err := runCtx.Err(); err != nil {
			return snapshot, err
		}
		state, lifecycleChanged := c.lifecycle.Observe()

		if state == StateStopping {
			cancel()
			return snapshot, context.Canceled
		}

		if state == StatePaused {
			select {
			case <-runCtx.Done():
				return snapshot, runCtx.Err()

			case <-lifecycleChanged:
				continue

			case <-progress:
				progressStats := stats.Snapshot()
				progressStats.Recovered = c.recoveredDocuments
				c.config.OnProgress(progressStats)

				continue
			}
		}

		if group.Ready(time.Now()) {
			if flushErr := flushLiveGroup(); flushErr != nil {
				return snapshot, flushErr
			}
		}

		for {
			if err := runCtx.Err(); err != nil {
				return snapshot, err
			}

			if state != StateRunning ||
				c.lifecycle.State() != StateRunning {

				break
			}

			workerSlots := c.config.Workers -
				len(outstanding)

			attemptSlots := c.config.MaxAttempts -
				stats.Attempted()

			documentSlots := c.config.MaxPages -
				c.totalStored(stats) -
				len(outstanding)

			claimLimit := min(
				workerSlots,
				attemptSlots,
				documentSlots,
			)

			if claimLimit <= 0 {
				break
			}

			tasks, claimErr := c.claimAvailableTasks(
				runCtx,
				time.Now(),
				activeOrigins,
				claimLimit,
			)

			if claimErr != nil {
				return snapshot, claimErr
			}

			if len(tasks) == 0 {
				break
			}

			for _, task := range tasks {
				outstanding[task.URL] = task
				stats.IncAttempted()
			}

			for _, task := range tasks {
				if err := runCtx.Err(); err != nil {
					return snapshot, err
				}

				origin := task.Origin

				_, allowed := c.allowedOrigins[origin]
				_, blocked := c.blockedOrigins[origin]

				if origin == "" || !allowed || blocked {
					if err := c.frontier.Block(
						runCtx,
						task.URL,
						"origin rejected by crawl policy",
					); err != nil {
						return snapshot, err
					}

					stats.IncBlocked()

					delete(outstanding, task.URL)

					continue
				}

				select {
				case pool.Jobs() <- task:
					activeOrigins[origin] = true

				case <-runCtx.Done():
					return snapshot, runCtx.Err()
				}
			}

			if group.Ready(time.Now()) {
				break
			}
		}

		if group.Ready(time.Now()) {
			if flushErr := flushLiveGroup(); flushErr != nil {
				return snapshot, flushErr
			}

			continue
		}

		if group.Len() > 0 &&
			group.Len() == len(outstanding) {

			if flushErr := flushLiveGroup(); flushErr != nil {
				return snapshot, flushErr
			}

			continue
		}

		select {
		case <-lifecycleChanged:
			continue

		default:
		}

		if state == StatePausing && len(outstanding) == 0 {
			if err := c.storage.Sync(); err != nil {
				return snapshot, fmt.Errorf(
					"synchronizing storage before pause: %w",
					err,
				)
			}

			c.lifecycle.markPaused()

			continue
		}

		if len(outstanding) == 0 {
			if c.totalStored(stats) >= c.config.MaxPages || stats.Attempted() >= c.config.MaxAttempts {
				return snapshot, runCtx.Err()
			}
			empty, queryErr := c.frontier.Empty(runCtx)
			if queryErr != nil {
				return snapshot, queryErr
			}
			if empty {
				return snapshot, runCtx.Err()
			}
		}

		var wakeTimer *time.Timer
		var wake <-chan time.Time
		var wakeAt time.Time

		canDispatch :=
			state == StateRunning &&
				len(outstanding) < c.config.Workers &&
				stats.Attempted() < c.config.MaxAttempts &&
				c.totalStored(stats)+len(outstanding) <
					c.config.MaxPages

		if canDispatch {
			next, ok, wakeErr := c.nextWakeAt(
				runCtx,
				activeOrigins,
			)

			if wakeErr != nil {
				return snapshot, wakeErr
			}

			if ok {
				wakeAt = next
			}
		}

		if group.Len() > 0 {
			if wakeAt.IsZero() ||
				group.deadline.Before(wakeAt) {

				wakeAt = group.deadline
			}
		}

		if !wakeAt.IsZero() {
			wakeTimer = time.NewTimer(
				max(0, time.Until(wakeAt)),
			)

			wake = wakeTimer.C
		}

		if len(outstanding) == 0 && wake == nil {
			return snapshot, fmt.Errorf("scheduler stalled with pending tasks")
		}
		stopWake := func() {
			if wakeTimer != nil {
				wakeTimer.Stop()
			}
		}
		select {
		case <-lifecycleChanged:
			stopWake()
			continue
		case <-wake:
			stopWake()
		case <-runCtx.Done():
			stopWake()
			return snapshot, runCtx.Err()
		case <-progress:
			stopWake()
			progressStats := stats.Snapshot()
			progressStats.Recovered = c.recoveredDocuments
			c.config.OnProgress(progressStats)
		case result, ok := <-pool.Results():
			stopWake()
			if !ok {
				if err := runCtx.Err(); err != nil {
					return snapshot, err
				}
				return snapshot, fmt.Errorf("worker pool closed prematurely")
			}
			targetURL := result.Task.URL
			if _, exists := outstanding[targetURL]; !exists {
				return snapshot, fmt.Errorf("result received for unclaimed task: %s", targetURL)
			}
			delete(activeOrigins, result.Task.Origin)
			if c.durableFrontier &&
				(result.Status == StatusSuccess ||
					result.Status == StatusEmpty) {

				group.Add(result)

				continue
			}

			if runCtx.Err() != nil {
				cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
				resultErr := c.handleResult(cleanupCtx, result, stats)
				stop()
				if resultErr != nil {
					return snapshot, errors.Join(runCtx.Err(), resultErr)
				}
				delete(outstanding, targetURL)
				return snapshot, runCtx.Err()
			}
			retried, retryErr := c.tryRetry(runCtx, result, stats)
			if retryErr != nil {
				return snapshot, retryErr
			}
			if retried {
				delete(outstanding, targetURL)
				continue
			}
			if resultErr := c.handleResult(runCtx, result, stats); resultErr != nil {
				return snapshot, resultErr
			}
			delete(outstanding, targetURL)
		}
	}
}
