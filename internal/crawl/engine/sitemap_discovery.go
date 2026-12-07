package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	fetch "search-engine/internal/crawl/fetcher"
	robotrules "search-engine/internal/crawl/robots"
	sitemapxml "search-engine/internal/crawl/sitemap"
	"search-engine/internal/urlutil"
)

type sitemapTask struct {
	URL   string
	Depth int
}

type SitemapDiscovery struct {
	URLs            []string
	SitemapsFetched int
	SitemapsFailed  int
	SitemapsBlocked int
	SitemapsRetried int
	CooldownUntil   time.Time
}

func fetchPoliteSitemap(
	ctx context.Context,
	targetURL string,
	fetcher *fetch.Fetcher,
	robots *robotrules.RobotsManager,
	policy sitemapxml.SitemapPolicy,
) (*sitemapxml.Sitemap, bool, error) {
	allowed, err := robots.AllowedContext(
		ctx,
		targetURL,
	)

	if err != nil {
		return nil, false, err
	}

	if !allowed {
		return nil, false, nil
	}

	if err := robots.WaitContext(
		ctx,
		targetURL,
	); err != nil {
		return nil, true, err
	}

	sitemap, err := fetcher.FetchSitemapContext(
		ctx,
		targetURL,
		policy,
	)

	return sitemap, true, err
}

func waitSitemapRetry(
	ctx context.Context,
	delay time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if delay <= 0 {
		return nil
	}

	timer := time.NewTimer(delay)

	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return ctx.Err()
	}
}

func fetchSitemapWithRetry(
	ctx context.Context,
	targetURL string,
	fetcher *fetch.Fetcher,
	robots *robotrules.RobotsManager,
	policy sitemapxml.SitemapPolicy,
	retryPolicy RetryPolicy,
	stats *SitemapDiscovery,
) (*sitemapxml.Sitemap, bool, error) {
	for retries := 0; ; retries++ {
		sitemap, allowed, err := fetchPoliteSitemap(
			ctx,
			targetURL,
			fetcher,
			robots,
			policy,
		)

		if err == nil || !allowed {
			return sitemap, allowed, err
		}

		if statusErr, ok := errors.AsType[*fetch.HTTPStatusError](err); ok {
			switch statusErr.StatusCode {
			case http.StatusTooManyRequests,
				http.StatusServiceUnavailable:

				now := time.Now()

				delay := retryPolicy.Backoff(retries)

				serverDelay, valid := ParseRetryAfter(
					statusErr.RetryAfter,
					now,
				)

				if valid && serverDelay > delay {
					delay = serverDelay
				}

				until := now.Add(delay)

				if until.After(stats.CooldownUntil) {
					stats.CooldownUntil = until
				}
			}
		}

		decision := retryPolicy.Decide(
			ctx,
			err,
			retries,
			time.Now(),
		)

		if !decision.ShouldRetry {
			return nil, true, err
		}

		if remaining := time.Until(stats.CooldownUntil); remaining > decision.Delay {
			decision.Delay = remaining
		}

		if err := waitSitemapRetry(
			ctx,
			decision.Delay,
		); err != nil {
			return nil, true, err
		}

		stats.SitemapsRetried++
	}
}

func DiscoverSitemaps(
	ctx context.Context,
	origin string,
	roots []string,
	fetcher *fetch.Fetcher,
	robots *robotrules.RobotsManager,
	policy sitemapxml.SitemapPolicy,
	retryPolicy RetryPolicy,
	maxURLs int,
) (SitemapDiscovery, error) {
	result := SitemapDiscovery{}

	if fetcher == nil || robots == nil {
		return result, fmt.Errorf(
			"invalid sitemap discovery dependencies",
		)
	}

	if err := policy.Validate(); err != nil {
		return result, err
	}

	if err := retryPolicy.Validate(); err != nil {
		return result, err
	}

	if maxURLs <= 0 {
		return result, fmt.Errorf(
			"invalid sitemap URL limit",
		)
	}

	normalizedOrigin, err := urlutil.Origin(origin)

	if err != nil {
		return result, err
	}

	origin = normalizedOrigin

	queue := make([]sitemapTask, 0)

	seenSitemaps := make(map[string]struct{})
	seenURLs := make(map[string]struct{})

	enqueue := func(rawURL string, depth int) {
		if depth > policy.MaxDepth {
			return
		}

		if len(seenSitemaps) >= policy.MaxSitemapsPerOrigin {
			return
		}

		normalized, err := urlutil.NormalizeURL(rawURL)

		if err != nil {
			return
		}

		targetOrigin, err := urlutil.NormalizedOrigin(
			normalized,
		)

		if err != nil || targetOrigin != origin {
			return
		}

		if _, exists := seenSitemaps[normalized]; exists {
			return
		}

		seenSitemaps[normalized] = struct{}{}

		queue = append(queue, sitemapTask{
			URL:   normalized,
			Depth: depth,
		})
	}

	for _, root := range roots {
		enqueue(root, 0)
	}

	for head := 0; head < len(queue); head++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		if len(result.URLs) >= maxURLs {
			break
		}

		task := queue[head]

		sitemap, allowed, err := fetchSitemapWithRetry(
			ctx,
			task.URL,
			fetcher,
			robots,
			policy,
			retryPolicy,
			&result,
		)

		if err != nil {
			result.SitemapsFailed++

			if ctx.Err() != nil {
				return result, ctx.Err()
			}

			var statusErr *fetch.HTTPStatusError

			if errors.As(err, &statusErr) {
				if statusErr.StatusCode == http.StatusNotFound ||
					statusErr.StatusCode == http.StatusGone {

					continue
				}
			}

			return result, fmt.Errorf(
				"sitemap %s: %w",
				task.URL,
				err,
			)
		}

		if !allowed {
			result.SitemapsBlocked++

			continue
		}

		result.SitemapsFetched++

		switch sitemap.Kind {
		case sitemapxml.SitemapIndex:
			for _, child := range sitemap.Sitemaps {
				enqueue(child, task.Depth+1)
			}

		case sitemapxml.SitemapURLSet:
			for _, target := range sitemap.URLs {
				if len(result.URLs) >= maxURLs {
					break
				}

				targetOrigin, err := urlutil.NormalizedOrigin(
					target,
				)

				if err != nil || targetOrigin != origin {
					continue
				}

				if _, exists := seenURLs[target]; exists {
					continue
				}

				seenURLs[target] = struct{}{}

				result.URLs = append(
					result.URLs,
					target,
				)
			}
		}
	}

	return result, nil

}
