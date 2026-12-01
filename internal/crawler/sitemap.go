package crawler

import (
	"context"
	"log"
	"sort"
	"time"
)

func (c *Crawler) discoverOriginSitemaps(
	ctx context.Context,
	stats *AtomicCrawlStats,
) error {
	if !c.config.EnableSitemaps {
		return nil
	}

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

		discovered, err := c.frontier.Discovered(ctx)

		if err != nil {
			return err
		}

		remaining :=
			c.config.MaxDiscovered - discovered

		if remaining <= 0 {
			break
		}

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

	if !result.CooldownUntil.After(time.Now()) {
		result.CooldownUntil = time.Time{}
	}

	return result, err
}
