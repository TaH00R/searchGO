package crawler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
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

	EnableSitemaps bool
	SitemapPolicy  *SitemapPolicy
	SitemapTimeout time.Duration

	// Optional frontier implementation.
	// Defaults to the in-memory frontier.
	Frontier TaskFrontier
}

type Crawler struct {
	config          Config
	fetcher         *Fetcher
	robots          *RobotsManager
	frontier        TaskFrontier
	storage         *Storage
	durableFrontier bool

	retryPolicy      RetryPolicy
	allowedOrigins   map[string]struct{}
	blockedOrigins   map[string]struct{}
	originCooldowns  map[string]time.Time
	started          atomic.Bool
	trapPolicy       TrapPolicy
	originDiscovered map[string]int
	sitemapPolicy    SitemapPolicy
}

func getOrigin(targetURL string) (string, error) {
	normalized, err := NormalizeURL(targetURL)
	if err != nil {
		return "", err
	}

	return getNormalizedOrigin(normalized)
}

func getNormalizedOrigin(normalized string) (string, error) {
	u, err := url.Parse(normalized)
	if err != nil {
		return "", err
	}

	if u.Host == "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf(
			"invalid normalized URL: %s",
			normalized,
		)
	}

	return u.Scheme + "://" + u.Host, nil
}

func (c *Crawler) InScope(targetURL string) bool {
	origin, err := getOrigin(targetURL)
	if err != nil {
		return false
	}

	_, exists := c.allowedOrigins[origin]

	return exists
}

func NewCrawler(
	config Config,
	fetcher *Fetcher,
	robots *RobotsManager,
	storage *Storage,
) (*Crawler, error) {
	if fetcher == nil ||
		robots == nil ||
		storage == nil {

		return nil, fmt.Errorf(
			"invalid crawler dependencies",
		)
	}

	if len(config.Seeds) == 0 {
		return nil, fmt.Errorf("no seed URLs provided")
	}

	if config.MaxPages <= 0 ||
		config.MaxDepth < 0 ||
		config.MaxAttempts <= 0 ||
		config.MaxDiscovered <= 0 {

		return nil, fmt.Errorf("invalid crawl limits")
	}

	if config.ProgressInterval < 0 {
		return nil, fmt.Errorf(
			"progress interval cannot be negative",
		)
	}

	if config.Workers < 0 || config.QueueSize < 0 {
		return nil, fmt.Errorf(
			"invalid worker configuration",
		)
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

	// Initialize retry policy.
	policy := DefaultRetryPolicy()

	if config.RetryPolicy != nil {
		policy = *config.RetryPolicy
	}

	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf(
			"invalid retry policy: %w",
			err,
		)
	}

	// Initialize trap policy.
	trapPolicy := DefaultTrapPolicy()

	if config.TrapPolicy != nil {
		trapPolicy = *config.TrapPolicy
	}

	if err := trapPolicy.Validate(); err != nil {
		return nil, err
	}

	if config.MaxDiscoveredPerOrigin < 0 {
		return nil, fmt.Errorf(
			"per-origin discovery limit cannot be negative",
		)
	}

	// Initialize sitemap policy.
	if config.SitemapTimeout < 0 {
		return nil, fmt.Errorf(
			"sitemap timeout cannot be negative",
		)
	}

	if config.SitemapTimeout == 0 {
		config.SitemapTimeout = 30 * time.Second
	}

	sitemapPolicy := DefaultSitemapPolicy()

	if config.SitemapPolicy != nil {
		sitemapPolicy = *config.SitemapPolicy
	}

	if err := sitemapPolicy.Validate(); err != nil {
		return nil, fmt.Errorf(
			"invalid sitemap policy: %w",
			err,
		)
	}

	// Initialize the configured frontier.
	frontier := config.Frontier

	if frontier == nil {
		memory, err := NewMemoryFrontierAdapter(
			config.MaxDiscovered,
		)

		if err != nil {
			return nil, err
		}

		frontier = memory
	}

	if frontier.Capacity() != config.MaxDiscovered {
		return nil, fmt.Errorf(
			"frontier capacity does not match crawl configuration",
		)
	}

	_, durable := frontier.(*SQLiteFrontier)

	ctx := context.Background()

	// Existing databases cannot be resumed until
	// persistent document recovery is implemented.
	discovered, err := frontier.Discovered(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"reading frontier state: %w",
			err,
		)
	}

	if discovered != 0 {
		return nil, fmt.Errorf(
			"existing frontier requires persistent document recovery",
		)
	}

	c := &Crawler{
		config:           config,
		fetcher:          fetcher,
		robots:           robots,
		storage:          storage,
		frontier:         frontier,
		durableFrontier:  durable,
		retryPolicy:      policy,
		allowedOrigins:   make(map[string]struct{}),
		blockedOrigins:   make(map[string]struct{}),
		originCooldowns:  make(map[string]time.Time),
		trapPolicy:       trapPolicy,
		originDiscovered: make(map[string]int),
		sitemapPolicy:    sitemapPolicy,
	}

	// Establish the allowed crawl scope.
	origins := config.AllowedOrigins

	if len(origins) == 0 {
		origins = config.Seeds
	}

	for _, raw := range origins {
		origin, err := getOrigin(raw)
		if err != nil {
			return nil, err
		}

		c.allowedOrigins[origin] = struct{}{}
	}

	// Validate every seed before modifying the frontier.
	// This prevents partial initialization when a later
	// seed fails validation.
	seedTasks := make([]CrawlTask, 0, len(config.Seeds))
	seenSeeds := make(map[string]struct{})
	seedOriginCounts := make(map[string]int)

	for _, seed := range config.Seeds {
		normalized, err := NormalizeURL(seed)
		if err != nil {
			return nil, err
		}

		origin, err := getNormalizedOrigin(normalized)
		if err != nil {
			return nil, err
		}

		if _, allowed := c.allowedOrigins[origin]; !allowed {
			return nil, fmt.Errorf(
				"seed outside crawl scope: %s",
				normalized,
			)
		}

		if _, exists := seenSeeds[normalized]; exists {
			continue
		}

		if reason := c.trapPolicy.Detect(normalized); reason != TrapNone {
			return nil, fmt.Errorf(
				"seed rejected by trap policy: %s (%s)",
				normalized,
				reason,
			)
		}

		if config.MaxDiscoveredPerOrigin > 0 &&
			seedOriginCounts[origin] >= config.MaxDiscoveredPerOrigin {

			return nil, fmt.Errorf(
				"seed URLs exceed discovery budget for %s",
				origin,
			)
		}

		if len(seedTasks) >= config.MaxDiscovered {
			return nil, fmt.Errorf(
				"too many seed URLs",
			)
		}

		seedTasks = append(seedTasks, CrawlTask{
			URL:    normalized,
			Depth:  0,
			Origin: origin,
		})

		seenSeeds[normalized] = struct{}{}
		seedOriginCounts[origin]++
	}

	// Insert validated seeds in one batch.
	inserted, err := c.frontier.PushBatch(
		ctx,
		seedTasks,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"scheduling seed URLs: %w",
			err,
		)
	}

	if inserted != len(seedTasks) {
		return nil, fmt.Errorf(
			"unable to schedule all seed URLs",
		)
	}

	for origin, count := range seedOriginCounts {
		c.originDiscovered[origin] = count
	}

	return c, nil
}

// applyOriginCooldown records an origin-wide cooldown
// following a rate-limited or unavailable response.
func (c *Crawler) applyOriginCooldown(
	result CrawlResult,
	now time.Time,
) {
	var statusErr *HTTPStatusError

	if !errors.As(result.Err, &statusErr) {
		return
	}

	switch statusErr.StatusCode {
	case http.StatusTooManyRequests,
		http.StatusServiceUnavailable:

	default:
		return
	}

	delay := c.retryPolicy.Backoff(
		result.Task.Retries,
	)

	serverDelay, valid := ParseRetryAfter(
		statusErr.RetryAfter,
		now,
	)

	if valid {
		delay = max(delay, serverDelay)
	}

	until := now.Add(delay)

	previous := c.originCooldowns[result.Task.Origin]

	if until.After(previous) {
		c.originCooldowns[result.Task.Origin] = until
	}
}

// taskReadyAt returns the effective scheduling
// deadline of a task.
func (c *Crawler) taskReadyAt(
	task CrawlTask,
) time.Time {
	if _, blocked := c.blockedOrigins[task.Origin]; blocked {
		return time.Time{}
	}

	readyAt := task.RetryAt

	cooldown := c.originCooldowns[task.Origin]

	if cooldown.After(readyAt) {
		readyAt = cooldown
	}

	return readyAt
}

// tryRetry schedules a persistent or in-memory retry.
func (c *Crawler) tryRetry(
	ctx context.Context,
	result CrawlResult,
	stats *AtomicCrawlStats,
) (bool, error) {
	if result.Status != StatusFailed {
		return false, nil
	}

	if result.Downloaded || result.BlockOrigin {
		return false, nil
	}

	now := time.Now()

	c.applyOriginCooldown(result, now)

	decision := c.retryPolicy.Decide(
		ctx,
		result.Err,
		result.Task.Retries,
		now,
	)

	if !decision.ShouldRetry {
		if ctx.Err() == nil &&
			!c.retryPolicy.CanRetry(result.Task.Retries) {

			var statusErr *HTTPStatusError

			retryable := IsRetryableError(
				ctx,
				result.Err,
			)

			if errors.As(result.Err, &statusErr) {
				retryable = IsRetryableStatus(
					statusErr.StatusCode,
				)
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

	// Include the origin cooldown in this task's
	// persisted retry deadline.
	if cooldown := c.originCooldowns[task.Origin]; cooldown.After(task.RetryAt) {
		task.RetryAt = cooldown
	}

	if err := c.frontier.ScheduleRetry(
		ctx,
		task.URL,
		task.RetryAt,
		result.Err,
	); err != nil {
		return false, fmt.Errorf(
			"scheduling retry: %w",
			err,
		)
	}

	stats.IncRetried()

	log.Printf(
		"[RETRY %d/%d] %s | ready at %s",
		task.Retries+1,
		c.retryPolicy.MaxRetries,
		task.URL,
		task.RetryAt.Format(time.RFC3339),
	)

	return true, nil
}

// discoverLinks validates and schedules newly
// discovered URLs through the common frontier API.
func (c *Crawler) discoverLinks(
	ctx context.Context,
	links []string,
	depth int,
	stats *AtomicCrawlStats,
) error {
	if depth > c.config.MaxDepth {
		return nil
	}

	if len(links) == 0 {
		return nil
	}

	discovered, err := c.frontier.Discovered(ctx)
	if err != nil {
		return err
	}

	remaining := c.config.MaxDiscovered - discovered

	for _, link := range links {
		if err := ctx.Err(); err != nil {
			return err
		}

		if remaining <= 0 {
			break
		}

		origin, err := getNormalizedOrigin(link)
		if err != nil {
			continue
		}

		if _, allowed := c.allowedOrigins[origin]; !allowed {
			continue
		}

		if _, blocked := c.blockedOrigins[origin]; blocked {
			continue
		}

		seen, err := c.frontier.Seen(ctx, link)
		if err != nil {
			return err
		}

		if seen {
			continue
		}

		if reason := c.trapPolicy.Detect(link); reason != TrapNone {
			stats.IncTrapRejected()
			continue
		}

		if c.config.MaxDiscoveredPerOrigin > 0 &&
			c.originDiscovered[origin] >= c.config.MaxDiscoveredPerOrigin {

			stats.IncOriginBudgetRejected()
			continue
		}

		inserted, err := c.frontier.Push(
			ctx,
			CrawlTask{
				URL:    link,
				Depth:  depth,
				Origin: origin,
			},
		)

		if err != nil {
			return fmt.Errorf(
				"inserting discovered URL: %w",
				err,
			)
		}

		if inserted {
			c.originDiscovered[origin]++
			discovered++
			remaining--

			stats.UpdateDiscovered(discovered)
		}
	}

	return nil
}

// handleResult processes a worker result and explicitly
// acknowledges its task in the frontier.
func (c *Crawler) handleResult(
	ctx context.Context,
	result CrawlResult,
	stats *AtomicCrawlStats,
) error {
	if result.Downloaded {
		stats.RecordDownload(result.Bytes)
	}

	targetURL := result.Task.URL

	if result.BlockOrigin &&
		result.Task.Origin != "" {

		c.blockedOrigins[result.Task.Origin] = struct{}{}
	}

	if result.Status == StatusSuccess ||
		result.Status == StatusEmpty {

		if err := c.discoverLinks(
			ctx,
			result.Links,
			result.Task.Depth+1,
			stats,
		); err != nil {
			return err
		}
	}

	switch result.Status {
	case StatusBlocked:
		reason := ""

		if result.Err != nil {
			reason = result.Err.Error()
		}

		if err := c.frontier.Block(
			ctx,
			targetURL,
			reason,
		); err != nil {
			return err
		}

		stats.IncBlocked()

		if result.Err != nil {
			log.Printf(
				"[BLOCKED] %s: %s",
				targetURL,
				reason,
			)
		}

	case StatusFailed:
		if err := c.frontier.Fail(
			ctx,
			targetURL,
			result.Err,
		); err != nil {
			return err
		}

		stats.IncFailed()

		log.Printf(
			"[FAILED] %s: %v",
			targetURL,
			result.Err,
		)

	case StatusEmpty:
		if err := c.frontier.Complete(
			ctx,
			targetURL,
		); err != nil {
			return err
		}

		stats.IncEmptyPages()

	case StatusCancelled:
		if err := c.frontier.Release(
			ctx,
			targetURL,
		); err != nil {
			return err
		}

		stats.IncCancelled()

	case StatusSuccess:
		if result.Document == nil {
			return fmt.Errorf(
				"successful result missing document",
			)
		}

		if stats.Stored() >= c.config.MaxPages {
			return fmt.Errorf(
				"document limit invariant violated",
			)
		}

		saved, err := c.storage.Save(
			*result.Document,
		)

		if err != nil {
			return fmt.Errorf(
				"saving document: %w",
				err,
			)
		}

		// A durable frontier must not acknowledge a
		// document before it reaches durable storage.
		if c.durableFrontier {
			if err := c.storage.Sync(); err != nil {
				return fmt.Errorf(
					"synchronizing document: %w",
					err,
				)
			}
		}

		if err := c.frontier.Complete(
			ctx,
			targetURL,
		); err != nil {
			return err
		}

		if !saved {
			stats.IncDuplicates()

			return nil
		}

		stats.IncStored()

		log.Printf(
			"[%d/%d] depth=%d | %s",
			stats.Stored(),
			c.config.MaxPages,
			result.Task.Depth,
			result.Document.URL,
		)

	default:
		return fmt.Errorf(
			"unknown crawl result status: %d",
			result.Status,
		)
	}

	return nil
}

func (c *Crawler) Run(
	ctx context.Context,
) (snapshot CrawlStats, err error) {
	if !c.started.CompareAndSwap(false, true) {
		return snapshot, fmt.Errorf(
			"crawler has already been started",
		)
	}

	stats := NewAtomicCrawlStats()

	runCtx, cancel := context.WithCancel(ctx)

	defer cancel()

	// Finalize storage and statistics even if
	// initialization or execution fails.
	defer func() {
		err = errors.Join(
			err,
			c.storage.Flush(),
		)

		cleanupCtx, stop := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

		defer stop()

		discovered, countErr :=
			c.frontier.Discovered(cleanupCtx)

		if countErr != nil {
			err = errors.Join(err, countErr)
		} else {
			stats.UpdateDiscovered(discovered)
		}

		stats.Finish()

		snapshot = stats.Snapshot()
	}()

	discovered, err := c.frontier.Discovered(runCtx)
	if err != nil {
		return snapshot, err
	}

	stats.UpdateDiscovered(discovered)

	// Discover sitemap URLs before starting workers.
	if err := c.discoverOriginSitemaps(
		runCtx,
		stats,
	); err != nil {
		return snapshot, err
	}

	worker := NewWorker(
		c.fetcher,
		c.robots,
		c.InScope,
	)

	pool, err := NewWorkerPool(
		runCtx,
		worker,
		c.config.Workers,
		c.config.QueueSize,
	)

	if err != nil {
		return snapshot, err
	}

	activeOrigins := make(map[string]bool)

	// Track the identity of every outstanding claim.
	outstanding := make(map[string]CrawlTask)

	// Stop workers, drain results and release any
	// unacknowledged claims during shutdown.
	defer func() {
		cancel()

		pool.CloseJobs()

		preserveResults := err == nil ||
			errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded)

		cleanupCtx, stop := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

		defer stop()

		for result := range pool.Results() {
			targetURL := result.Task.URL

			if _, exists := outstanding[targetURL]; !exists {
				continue
			}

			if !preserveResults {
				continue
			}

			if resultErr := c.handleResult(
				cleanupCtx,
				result,
				stats,
			); resultErr != nil {

				err = errors.Join(err, resultErr)

				preserveResults = false

				continue
			}

			delete(outstanding, targetURL)
		}

		<-pool.Done()

		// Use a separate context for task release so
		// result processing cannot exhaust its deadline.
		releaseCtx, stopRelease := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

		defer stopRelease()

		for targetURL := range outstanding {
			if releaseErr := c.frontier.Release(
				releaseCtx,
				targetURL,
			); releaseErr != nil {

				err = errors.Join(err, releaseErr)
			}

			stats.IncCancelled()
		}
	}()

	var progress <-chan time.Time

	if c.config.ProgressInterval > 0 &&
		c.config.OnProgress != nil {

		ticker := time.NewTicker(
			c.config.ProgressInterval,
		)

		defer ticker.Stop()

		progress = ticker.C
	}

	for {
		if err := runCtx.Err(); err != nil {
			return snapshot, err
		}

		// Dispatch eligible tasks while respecting
		// worker, attempt and document limits.
		for len(outstanding) < c.config.Workers &&
			stats.Attempted() < c.config.MaxAttempts &&
			stats.Stored()+len(outstanding) < c.config.MaxPages {

			if err := runCtx.Err(); err != nil {
				return snapshot, err
			}

			now := time.Now()

			task, ok, claimErr := c.frontier.Claim(
				runCtx,
				now,
				c.excludedOrigins(
					activeOrigins,
					now,
				),
			)

			if claimErr != nil {
				return snapshot, claimErr
			}

			if !ok {
				break
			}

			// Record the claim before dispatching.
			// Cancellation must not lose this task.
			outstanding[task.URL] = task

			stats.IncAttempted()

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

		// Check whether the crawl has finished.
		if len(outstanding) == 0 {
			if stats.Stored() >= c.config.MaxPages ||
				stats.Attempted() >= c.config.MaxAttempts {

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

		// Determine the next scheduler wake time.
		var wakeTimer *time.Timer
		var wake <-chan time.Time

		canDispatch :=
			len(outstanding) < c.config.Workers &&
				stats.Attempted() < c.config.MaxAttempts &&
				stats.Stored()+len(outstanding) < c.config.MaxPages

		if canDispatch {
			next, ok, wakeErr := c.nextWakeAt(
				runCtx,
				activeOrigins,
			)

			if wakeErr != nil {
				return snapshot, wakeErr
			}

			if ok {
				wakeTimer = time.NewTimer(
					max(0, time.Until(next)),
				)

				wake = wakeTimer.C
			}
		}

		if len(outstanding) == 0 && wake == nil {
			return snapshot, fmt.Errorf(
				"scheduler stalled with pending tasks",
			)
		}

		stopWake := func() {
			if wakeTimer != nil {
				wakeTimer.Stop()
			}
		}

		select {
		case <-wake:
			stopWake()

		case <-runCtx.Done():
			stopWake()

			return snapshot, runCtx.Err()

		case <-progress:
			stopWake()

			c.config.OnProgress(
				stats.Snapshot(),
			)

		case result, ok := <-pool.Results():
			stopWake()

			if !ok {
				if err := runCtx.Err(); err != nil {
					return snapshot, err
				}

				return snapshot, fmt.Errorf(
					"worker pool closed prematurely",
				)
			}

			targetURL := result.Task.URL

			if _, exists := outstanding[targetURL]; !exists {
				return snapshot, fmt.Errorf(
					"result received for unclaimed task: %s",
					targetURL,
				)
			}

			delete(
				activeOrigins,
				result.Task.Origin,
			)

			// A cancelled run leaves this claim for
			// shutdown recovery.
			if runCtx.Err() != nil {
				return snapshot, runCtx.Err()
			}

			retried, retryErr := c.tryRetry(
				runCtx,
				result,
				stats,
			)

			if retryErr != nil {
				return snapshot, retryErr
			}

			if retried {
				delete(outstanding, targetURL)

				continue
			}

			if resultErr := c.handleResult(
				runCtx,
				result,
				stats,
			); resultErr != nil {

				return snapshot, resultErr
			}

			delete(outstanding, targetURL)
		}
	}
}
