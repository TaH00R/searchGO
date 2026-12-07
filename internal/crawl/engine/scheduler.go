package engine

import (
	"context"
	"sort"
	"time"

	frontierdb "search-engine/internal/crawl/frontier"
)

func (c *Crawler) excludedOrigins(
	activeOrigins map[string]bool,
	now time.Time,
) []string {
	excluded := make(map[string]struct{})

	for origin, active := range activeOrigins {
		if active {
			excluded[origin] = struct{}{}
		}
	}

	for origin, until := range c.originCooldowns {
		if !until.After(now) {
			delete(c.originCooldowns, origin)

			continue
		}

		if _, blocked := c.blockedOrigins[origin]; blocked {
			continue
		}

		excluded[origin] = struct{}{}
	}

	origins := make(
		[]string,
		0,
		len(excluded),
	)

	for origin := range excluded {
		origins = append(
			origins,
			origin,
		)
	}

	sort.Strings(origins)

	return origins
}

func (c *Crawler) nextWakeAt(
	ctx context.Context,
	activeOrigins map[string]bool,
) (time.Time, bool, error) {
	now := time.Now()

	excluded := c.excludedOrigins(
		activeOrigins,
		now,
	)

	earliest, found, err := c.frontier.NextReadyAt(
		ctx,
		excluded,
	)

	if err != nil {
		return time.Time{}, false, err
	}

	for origin, until := range c.originCooldowns {
		if activeOrigins[origin] {
			continue
		}

		if _, blocked := c.blockedOrigins[origin]; blocked {
			continue
		}

		if !until.After(now) {
			continue
		}

		if !found || until.Before(earliest) {
			earliest = until

			found = true
		}
	}

	return earliest, found, nil
}

func (c *Crawler) claimAvailableTasks(
	ctx context.Context,
	now time.Time,
	activeOrigins map[string]bool,
	limit int,
) ([]frontierdb.CrawlTask, error) {
	if limit <= 0 {
		return nil, nil
	}

	excluded := c.excludedOrigins(
		activeOrigins,
		now,
	)

	if limit > 1 {
		if frontier, ok := c.frontier.(*frontierdb.SQLiteFrontier); ok {
			return frontier.ClaimBatch(
				ctx,
				now,
				excluded,
				min(limit, frontierdb.MaxClaimBatchSize),
			)
		}
	}

	task, claimed, err := c.frontier.Claim(
		ctx,
		now,
		excluded,
	)

	if err != nil {
		return nil, err
	}

	if !claimed {
		return nil, nil
	}

	return []frontierdb.CrawlTask{task}, nil
}

func (c *Crawler) seenURLs(
	ctx context.Context,
	urls []string,
) (map[string]struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if frontier, ok := c.frontier.(*frontierdb.SQLiteFrontier); ok {
		return frontier.SeenBatch(ctx, urls)
	}

	seen := make(map[string]struct{})

	for _, targetURL := range urls {
		exists, err := c.frontier.Seen(
			ctx,
			targetURL,
		)

		if err != nil {
			return nil, err
		}

		if exists {
			seen[targetURL] = struct{}{}
		}
	}

	return seen, nil
}
