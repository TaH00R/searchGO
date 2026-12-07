package robots

import (
	"context"
	"strings"

	"search-engine/internal/urlutil"
)

func extractSitemaps(body []byte) []string {
	var sitemaps []string

	seen := make(map[string]struct{})

	for _, line := range strings.Split(
		string(body),
		"\n",
	) {
		line, _, _ = strings.Cut(line, "#")

		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		key, value, found := strings.Cut(line, ":")

		if !found {
			continue
		}

		if !strings.EqualFold(
			strings.TrimSpace(key),
			"sitemap",
		) {
			continue
		}

		normalized, err := urlutil.NormalizeURL(
			strings.TrimSpace(value),
		)

		if err != nil {
			continue
		}

		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}

		sitemaps = append(
			sitemaps,
			normalized,
		)
	}

	return sitemaps
}

func (r *RobotsManager) SitemapsContext(
	ctx context.Context,
	targetURL string,
) ([]string, error) {
	origin, err := urlutil.Origin(targetURL)

	if err != nil {
		return nil, err
	}

	state := r.getOriginState(origin)

	if err := state.lock(ctx); err != nil {
		return nil, err
	}

	defer state.unlock()

	rules, err := r.getRulesLocked(
		ctx,
		origin,
		state,
	)

	if err != nil {
		return nil, err
	}

	return append(
		[]string(nil),
		rules.sitemaps...,
	), nil
}
