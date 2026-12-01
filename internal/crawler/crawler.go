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
	EnableSitemaps         bool
	SitemapPolicy          *SitemapPolicy
	SitemapTimeout         time.Duration
}

type Crawler struct {
	config           Config
	fetcher          *Fetcher
	robots           *RobotsManager
	frontier         *Frontier
	storage          *Storage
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

	c := &Crawler{
		config:  config,
		fetcher: fetcher,
		robots:  robots,
		storage: storage,
		frontier: NewBoundedFrontier(
			config.MaxDiscovered,
		),
		retryPolicy:      policy,
		allowedOrigins:   make(map[string]struct{}),
		blockedOrigins:   make(map[string]struct{}),
		originCooldowns:  make(map[string]time.Time),
		trapPolicy:       trapPolicy,
		originDiscovered: make(map[string]int),
		sitemapPolicy:    sitemapPolicy,
	}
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
	// Normalize, validate and schedule seed URLs.
	for _, seed := range config.Seeds {
		normalized, err := NormalizeURL(seed)

		if err != nil {
			return nil, err
		}

		origin, err := getNormalizedOrigin(normalized)

		if err != nil {
			return nil, err
		}

		// Ensure the seed belongs to the allowed scope.
		if _, allowed := c.allowedOrigins[origin]; !allowed {
			return nil, fmt.Errorf(
				"seed outside crawl scope: %s",
				normalized,
			)
		}

		// Duplicate seeds should not consume discovery budget.
		if c.frontier.Seen(normalized) {
			continue
		}

		// Reject potential crawler traps.
		if reason := c.trapPolicy.Detect(normalized); reason != TrapNone {
			return nil, fmt.Errorf(
				"seed rejected by trap policy: %s (%s)",
				normalized,
				reason,
			)
		}

		// Enforce the per-origin discovery budget.
		if c.config.MaxDiscoveredPerOrigin > 0 &&
			c.originDiscovered[origin] >= c.config.MaxDiscoveredPerOrigin {

			return nil, fmt.Errorf(
				"seed URLs exceed discovery budget for %s",
				origin,
			)
		}

		// Enforce the global discovery budget.
		if c.frontier.Discovered() >= config.MaxDiscovered {
			return nil, fmt.Errorf(
				"too many seed URLs",
			)
		}

		// Schedule the validated seed.
		if !c.frontier.Push(CrawlTask{
			URL:    normalized,
			Depth:  0,
			Origin: origin,
		}) {
			return nil, fmt.Errorf(
				"unable to schedule seed: %s",
				normalized,
			)
		}

		// Count only successfully scheduled URLs.
		c.originDiscovered[origin]++
	}

	return c, nil
}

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

func (c *Crawler) tryRetry(
	ctx context.Context,
	result CrawlResult,
	stats *AtomicCrawlStats,
) bool {
	if result.Status != StatusFailed {
		return false
	}
	if result.Downloaded || result.BlockOrigin {
		return false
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
		return false
	}
	if stats.Attempted() >= c.config.MaxAttempts {
		return false
	}
	task := result.Task
	task.Retries++
	task.RetryAt = now.Add(decision.Delay)
	if !c.frontier.Requeue(task) {
		return false
	}
	stats.IncRetried()
	log.Printf(
		"[RETRY %d/%d] %s | ready at %s",
		task.Retries,
		c.retryPolicy.MaxRetries,
		task.URL,
		c.taskReadyAt(task).Format(time.RFC3339),
	)
	return true
}

func (c *Crawler) discoverLinks(
	links []string,
	depth int,
	stats *AtomicCrawlStats,
) {
	if depth > c.config.MaxDepth {
		return
	}

	for _, link := range links {
		if c.frontier.Discovered() >=
			c.config.MaxDiscovered {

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

		if c.frontier.Seen(link) {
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

		if c.frontier.Push(CrawlTask{
			URL:    link,
			Depth:  depth,
			Origin: origin,
		}) {
			c.originDiscovered[origin]++
		}
	}
}

func (c *Crawler) handleResult(
	result CrawlResult,
	stats *AtomicCrawlStats,
) error {
	if result.Downloaded {
		stats.RecordDownload(result.Bytes)
	}
	if result.BlockOrigin &&
		result.Task.Origin != "" {
		c.blockedOrigins[result.Task.Origin] = struct{}{}
	}
	if result.Status == StatusSuccess ||
		result.Status == StatusEmpty {
		c.discoverLinks(
			result.Links,
			result.Task.Depth+1,
			stats,
		)
	}
	stats.UpdateDiscovered(
		c.frontier.Discovered(),
	)
	switch result.Status {
	case StatusBlocked:
		stats.IncBlocked()
		if result.Err != nil {
			log.Printf(
				"[BLOCKED] %s: %v",
				result.Task.URL,
				result.Err,
			)
		}
	case StatusFailed:
		stats.IncFailed()
		log.Printf(
			"[FAILED] %s: %v",
			result.Task.URL,
			result.Err,
		)
	case StatusEmpty:
		stats.IncEmptyPages()
	case StatusCancelled:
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
	stats.UpdateDiscovered(
		c.frontier.Discovered(),
	)
	runCtx, cancel := context.WithCancel(ctx)
	inFlight := 0
	defer cancel()

	if err := c.discoverOriginSitemaps(
		runCtx,
		stats,
	); err != nil {
		stats.UpdateDiscovered(
			c.frontier.Discovered(),
		)

		stats.Finish()

		return stats.Snapshot(),
			errors.Join(err, c.storage.Flush())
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
		stats.Finish()
		return stats.Snapshot(), err
	}
	defer func() {
		cancel()
		pool.CloseJobs()
		<-pool.Done()
		preserveResults := err == nil ||
			errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded)
		for result := range pool.Results() {
			inFlight--
			if !preserveResults {
				stats.IncCancelled()
				continue
			}
			if resultErr := c.handleResult(
				result,
				stats,
			); resultErr != nil {
				err = errors.Join(err, resultErr)
				stats.IncFailed()
				preserveResults = false
			}
		}
		for inFlight > 0 {
			stats.IncCancelled()
			inFlight--
		}
		err = errors.Join(
			err,
			c.storage.Flush(),
		)
		stats.UpdateDiscovered(
			c.frontier.Discovered(),
		)
		stats.Finish()
		snapshot = stats.Snapshot()
	}()
	activeOrigins := make(map[string]bool)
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
		for inFlight < c.config.Workers &&
			stats.Attempted() < c.config.MaxAttempts &&
			stats.Stored()+inFlight < c.config.MaxPages {
			if err := runCtx.Err(); err != nil {
				return snapshot, err
			}
			task, ok := c.frontier.PopEligible(
				func(task CrawlTask) bool {
					origin := task.Origin
					if origin == "" {
						return true
					}
					if _, blocked := c.blockedOrigins[origin]; blocked {
						return true
					}
					if activeOrigins[origin] {
						return false
					}
					return !c.taskReadyAt(task).After(time.Now())
				},
			)
			if !ok {
				break
			}
			origin := task.Origin
			_, allowed := c.allowedOrigins[origin]
			if origin == "" || !allowed {
				stats.IncAttempted()
				stats.IncBlocked()
				continue
			}
			if _, blocked := c.blockedOrigins[origin]; blocked {
				stats.IncAttempted()
				stats.IncBlocked()
				continue
			}
			select {
			case pool.Jobs() <- task:
				stats.IncAttempted()
				inFlight++
				activeOrigins[origin] = true
			case <-runCtx.Done():
				return snapshot, runCtx.Err()
			}
		}
		if inFlight == 0 {
			if stats.Stored() >= c.config.MaxPages ||
				stats.Attempted() >= c.config.MaxAttempts ||
				c.frontier.Empty() {
				return snapshot, runCtx.Err()
			}
		}
		var wakeTimer *time.Timer
		var wake <-chan time.Time
		canDispatch := inFlight < c.config.Workers &&
			stats.Attempted() < c.config.MaxAttempts &&
			stats.Stored()+inFlight < c.config.MaxPages
		if canDispatch {
			if next, ok := c.nextWakeAt(activeOrigins); ok {
				wakeTimer = time.NewTimer(max(0, time.Until(next)))
				wake = wakeTimer.C
			}
		}
		if inFlight == 0 && wake == nil {
			return snapshot, fmt.Errorf("scheduler stalled with pending tasks")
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
			c.config.OnProgress(stats.Snapshot())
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
			inFlight--
			delete(activeOrigins, result.Task.Origin)
			if c.tryRetry(runCtx, result, stats) {
				continue
			}
			if err := c.handleResult(
				result,
				stats,
			); err != nil {
				stats.IncFailed()
				return snapshot, err
			}
		}
	}
}

func (c *Crawler) nextWakeAt(activeOrigins map[string]bool) (time.Time, bool) {
	var earliest time.Time
	found := false
	c.frontier.NextReadyAt(func(task CrawlTask) time.Time {
		if activeOrigins[task.Origin] {
			return time.Time{}
		}
		readyAt := c.taskReadyAt(task)
		if !found || readyAt.Before(earliest) {
			earliest = readyAt
			found = true
		}
		return readyAt
	})
	return earliest, found
}
