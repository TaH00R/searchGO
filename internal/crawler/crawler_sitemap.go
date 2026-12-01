package crawler

import (
	"context"
	"log"
	"sort"
	"time"
)

// discoverOriginSitemaps discovers sitemap URLs
// before the document worker pool starts.
func (c *Crawler) discoverOriginSitemaps(
	ctx context.Context,
	stats *AtomicCrawlStats,
) error {
	if !c.config.EnableSitemaps {
		return nil
	}

	// Sort origins to ensure deterministic discovery
	// order instead of relying on map iteration.
	origins := make(
		[]string,
		0,
		len(c.allowedOrigins),
	)

	for origin := range c.allowedOrigins {
		origins = append(
			origins,
			origin,
		)
	}

	sort.Strings(origins)

	for _, origin := range origins {
		if err := ctx.Err(); err != nil {
			return err
		}

		// Respect the remaining global budget.
		discovered, err := c.frontier.Discovered(ctx)

		if err != nil {
			return err
		}

		remaining :=
			c.config.MaxDiscovered - discovered

		if remaining <= 0 {
			break
		}

		// Respect the remaining per-origin budget.
		if c.config.MaxDiscoveredPerOrigin > 0 {
			originRemaining :=
				c.config.MaxDiscoveredPerOrigin -
					c.originDiscovered[origin]

			if originRemaining <= 0 {
				continue
			}

			if originRemaining < remaining {
				remaining = originRemaining
			}
		}

		result, err := c.discoverSingleOriginSitemap(
			ctx,
			origin,
			remaining,
		)

		// Carry sitemap cooldowns into the normal
		// document crawl scheduler.
		previous := c.originCooldowns[origin]

		if result.CooldownUntil.After(previous) {
			c.originCooldowns[origin] =
				result.CooldownUntil
		}

		if ctx.Err() != nil {
			stats.RecordSitemapDiscovery(
				result,
				0,
			)

			return ctx.Err()
		}

		before, countErr :=
			c.frontier.Discovered(ctx)

		if countErr != nil {
			return countErr
		}

		// Reuse the existing frontier filtering
		// and discovery budget checks.
		if discoveryErr := c.discoverLinks(
			ctx,
			result.URLs,
			0,
			stats,
		); discoveryErr != nil {

			return discoveryErr
		}

		after, countErr :=
			c.frontier.Discovered(ctx)

		if countErr != nil {
			return countErr
		}

		added := after - before

		stats.RecordSitemapDiscovery(
			result,
			added,
		)

		stats.UpdateDiscovered(after)

		if err != nil {
			log.Printf(
				"[SITEMAP ERROR] %s: %v",
				origin,
				err,
			)
		}

		log.Printf(
			"[SITEMAP] %s | fetched=%d | added=%d | failed=%d",
			origin,
			result.SitemapsFetched,
			added,
			result.SitemapsFailed,
		)
	}

	return nil
}

// discoverSingleOriginSitemap performs bounded
// sitemap discovery for a single crawl origin.
func (c *Crawler) discoverSingleOriginSitemap(
	ctx context.Context,
	origin string,
	maxURLs int,
) (SitemapDiscovery, error) {
	originCtx, cancel := context.WithTimeout(
		ctx,
		c.config.SitemapTimeout,
	)

	defer cancel()

	roots, err := c.robots.SitemapsContext(
		originCtx,
		origin,
	)

	if err != nil {
		return SitemapDiscovery{}, err
	}

	// Fall back to the conventional sitemap location
	// when robots.txt has no sitemap declarations.
	if len(roots) == 0 {
		roots = []string{
			origin + "/sitemap.xml",
		}
	}

	result, err := DiscoverSitemaps(
		originCtx,
		origin,
		roots,
		c.fetcher,
		c.robots,
		c.sitemapPolicy,
		c.retryPolicy,
		maxURLs,
	)

	// Discard expired cooldowns.
	if !result.CooldownUntil.After(time.Now()) {
		result.CooldownUntil = time.Time{}
	}

	return result, err
}
