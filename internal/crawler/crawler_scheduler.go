package crawler

import (
	"context"
	"sort"
	"time"
)

// excludedOrigins returns origins that cannot currently
// receive another crawl task.
//
// Reasons for exclusion include:
//   - An existing active worker.
//   - An unexpired origin cooldown.
func (c *Crawler) excludedOrigins(
	activeOrigins map[string]bool,
	now time.Time,
) []string {
	excluded := make(map[string]struct{})

	// An origin can have at most one active task.
	for origin, active := range activeOrigins {
		if active {
			excluded[origin] = struct{}{}
		}
	}

	// Respect origin-wide cooldowns.
	for origin, until := range c.originCooldowns {
		if !until.After(now) {
			delete(c.originCooldowns, origin)

			continue
		}

		// Permanently blocked origins should remain
		// claimable so the coordinator can terminate
		// their tasks without issuing network requests.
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

	// Deterministic ordering simplifies testing
	// and produces stable SQL parameter ordering.
	sort.Strings(origins)

	return origins
}

// nextWakeAt calculates the next time the coordinator
// should reevaluate its pending crawl tasks.
//
// This combines individual retry deadlines with
// origin-wide cooldown deadlines.
func (c *Crawler) nextWakeAt(
	ctx context.Context,
	activeOrigins map[string]bool,
) (time.Time, bool, error) {
	now := time.Now()

	excluded := c.excludedOrigins(
		activeOrigins,
		now,
	)

	// Find the earliest task deadline among
	// currently available origins.
	earliest, found, err := c.frontier.NextReadyAt(
		ctx,
		excluded,
	)

	if err != nil {
		return time.Time{}, false, err
	}

	// An origin might leave cooldown before the
	// next available task reaches its retry deadline.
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
