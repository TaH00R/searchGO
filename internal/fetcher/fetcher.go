package fetcher

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"
)

type FetcherConfig struct {
	Timeout             time.Duration
	UserAgent           string
	MaxBytes            int64
	MaxIdleConns        int
	MaxIdleConnsPerHost int
	MaxConnsPerHost     int
	IdleConnTimeout     time.Duration
}

type Fetcher struct {
	client    *http.Client
	userAgent string
	maxBytes  int64
}

type FetchResult struct {
	URL         string
	FinalURL    string
	StatusCode  int
	ContentType string
	Body        []byte
	FetchedAt   time.Time
	Duration    time.Duration
}

func DefaultFetcherConfig() FetcherConfig {
	return FetcherConfig{
		Timeout:             15 * time.Second,
		UserAgent:           "SearchEngineBot/1.0",
		MaxBytes:            5 * 1024 * 1024,
		MaxIdleConns:        128,
		MaxIdleConnsPerHost: 4,
		MaxConnsPerHost:     4,
		IdleConnTimeout:     90 * time.Second,
	}
}

func NewFetcher(
	timeout time.Duration,
	userAgent string,
	maxBytes int64,
) *Fetcher {
	config := DefaultFetcherConfig()

	config.Timeout = timeout
	config.UserAgent = userAgent
	config.MaxBytes = maxBytes

	return NewFetcherWithConfig(config)
}

func NewFetcherWithConfig(config FetcherConfig) *Fetcher {
	defaults := DefaultFetcherConfig()

	if config.Timeout <= 0 {
		config.Timeout = defaults.Timeout
	}

	if config.UserAgent == "" {
		config.UserAgent = defaults.UserAgent
	}

	if config.MaxBytes <= 0 {
		config.MaxBytes = defaults.MaxBytes
	}

	if config.MaxIdleConns <= 0 {
		config.MaxIdleConns = defaults.MaxIdleConns
	}

	if config.MaxIdleConnsPerHost <= 0 {
		config.MaxIdleConnsPerHost =
			defaults.MaxIdleConnsPerHost
	}

	if config.MaxConnsPerHost <= 0 {
		config.MaxConnsPerHost =
			defaults.MaxConnsPerHost
	}

	if config.IdleConnTimeout <= 0 {
		config.IdleConnTimeout =
			defaults.IdleConnTimeout
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = config.MaxIdleConns
	transport.MaxIdleConnsPerHost = config.MaxIdleConnsPerHost
	transport.MaxConnsPerHost = config.MaxConnsPerHost
	transport.IdleConnTimeout = config.IdleConnTimeout

	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.ForceAttemptHTTP2 = true
	transport.DisableKeepAlives = false

	client := &http.Client{
		Transport: transport,
		Timeout:   config.Timeout,

		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	return &Fetcher{
		client:    client,
		userAgent: config.UserAgent,
		maxBytes:  config.MaxBytes,
	}

}

func (f *Fetcher) Fetch(targetURL string) (*FetchResult, error) {
	return f.FetchContext(context.Background(), targetURL)
}

func (f *Fetcher) FetchContext(ctx context.Context, targetURL string) (*FetchResult, error) {
	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", "text/html")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching URL: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{
			StatusCode: resp.StatusCode,
			RetryAfter: resp.Header.Get("Retry-After"),
			Location:   resp.Header.Get("Location"),
		}
	}

	contentType := resp.Header.Get("Content-Type")

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, fmt.Errorf("parsing content type: %w", err)
	}
	if mediaType != "text/html" {
		return nil, fmt.Errorf("unsupported content type: %s", mediaType)
	}

	if resp.ContentLength > f.maxBytes {
		return nil, fmt.Errorf(
			"response body exceeds max bytes: %d > %d",
			resp.ContentLength,
			f.maxBytes,
		)
	}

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

func (f *Fetcher) CloseIdleConnections() {
	f.client.CloseIdleConnections()
}

type HTTPStatusError struct {
	StatusCode int
	RetryAfter string
	Location   string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("unexpected status code: %d", e.StatusCode)
}
