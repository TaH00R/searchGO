/*
A fetcher is responsible for fetching web pages and
returning the content along with metadata
such as status code, content type, and fetch duration.
It uses an HTTP client with a specified timeout, user agent, and maximum byte limit for the response body.
The Fetcher ensures that only HTML content is processed and handles errors appropriately.
*/

package crawler

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"
)

// responsible for fetching web pages
type Fetcher struct {
	client    *http.Client
	userAgent string
	maxBytes  int64
}

// result of a fetch operation
type FetchResult struct {
	URL         string
	FinalURL    string
	StatusCode  int
	ContentType string
	Body        []byte
	FetchedAt   time.Time
	Duration    time.Duration
}

// constructor for Fetcher
func NewFetcher(
	timeout time.Duration,
	userAgent string,
	maxBytes int64,
) *Fetcher {
	return &Fetcher{
		client: &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
		},
		userAgent: userAgent,
		maxBytes:  maxBytes,
	}
}

// fetches the content of the given URL and returns a FetchResult
func (f *Fetcher) Fetch(targetURL string) (*FetchResult, error) {
	return f.FetchContext(context.Background(), targetURL)
}

func (f *Fetcher) FetchContext(ctx context.Context, targetURL string) (*FetchResult, error) {
	start := time.Now()

	// create a new HTTP GET request
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	// set the User-Agent header to identify the crawler
	req.Header.Set("User-Agent", f.userAgent)

	// perform the HTTP request
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching URL: %w", err)
	}

	// ensure the response body is closed after reading
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode}
	}

	// content type validation
	contentType := resp.Header.Get("Content-Type")

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, fmt.Errorf("parsing content type: %w", err)
	}
	if mediaType != "text/html" {
		return nil, fmt.Errorf("unsupported content type: %s", mediaType)
	}

	// limit the size of the response body to prevent excessive memory usage
	reader := io.LimitReader(resp.Body, f.maxBytes+1)

	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	if int64(len(body)) > f.maxBytes {
		return nil, fmt.Errorf("response body exceeds max bytes: %d > %d", len(body), f.maxBytes)
	}

	return &FetchResult{
		URL:         targetURL,
		FinalURL:    resp.Request.URL.String(),
		StatusCode:  resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        body,
		FetchedAt:   time.Now(),
		Duration:    time.Since(start),
	}, nil

}

type HTTPStatusError struct{ StatusCode int }

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("unexpected status code: %d", e.StatusCode)
}
