package crawler

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

func (f *Fetcher) FetchSitemapContext(
	ctx context.Context,
	targetURL string,
	policy SitemapPolicy,
) (*Sitemap, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		targetURL,
		nil,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"creating sitemap request: %w",
			err,
		)
	}

	req.Header.Set("User-Agent", f.userAgent)

	req.Header.Set(
		"Accept",
		"application/xml, text/xml, application/gzip, */*;q=0.1",
	)

	req.Header.Set("Accept-Encoding", "identity")

	client := *f.client

	client.CheckRedirect = func(
		req *http.Request,
		via []*http.Request,
	) error {
		return http.ErrUseLastResponse
	}

	resp, err := client.Do(req)

	if err != nil {
		return nil, fmt.Errorf(
			"fetching sitemap: %w",
			err,
		)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{
			StatusCode: resp.StatusCode,
			RetryAfter: resp.Header.Get("Retry-After"),
		}
	}
	// Reject oversized responses before reading them
	// when the server provides a content length.
	if resp.ContentLength > policy.MaxInputBytes {
		return nil, fmt.Errorf(
			"sitemap response exceeds input limit",
		)
	}

	body, err := io.ReadAll(
		io.LimitReader(
			resp.Body,
			policy.MaxInputBytes+1,
		),
	)

	if err != nil {
		return nil, fmt.Errorf(
			"reading sitemap response: %w",
			err,
		)
	}

	if int64(len(body)) > policy.MaxInputBytes {
		return nil, fmt.Errorf(
			"sitemap response exceeds input limit",
		)
	}

	return DecodeSitemap(body, policy)
}
