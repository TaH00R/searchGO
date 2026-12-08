package loadtest

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BaseURL        string
	Workers        int
	Duration       time.Duration
	Warmup         time.Duration
	RequestTimeout time.Duration
	Queries        []string
	Mode           string
	Rank           string
	Strategy       string
	ExactCount     bool
	Limit          int
	KeepAlive      bool
}

func DefaultConfig() Config {
	return Config{
		BaseURL:        "http://127.0.0.1:9090",
		Workers:        100,
		Duration:       15 * time.Second,
		Warmup:         3 * time.Second,
		RequestTimeout: 5 * time.Second,
		Queries: []string{
			"new york",
			"market",
			"stock market",
			"united states",
			"technology",
			"world news",
			"oil prices",
			"new york market technology",
		},
		Mode:       "and",
		Rank:       "bm25",
		Strategy:   "auto",
		ExactCount: true,
		Limit:      10,
		KeepAlive:  true,
	}
}

func (c Config) Validate() error {
	parsed, err := url.Parse(c.BaseURL)

	if err != nil ||
		parsed.Host == "" ||
		(parsed.Scheme != "http" &&
			parsed.Scheme != "https") {
		return fmt.Errorf("invalid base URL")
	}

	if parsed.RawQuery != "" ||
		parsed.Fragment != "" ||
		parsed.User != nil {
		return fmt.Errorf("base URL must not contain query parameters, credentials or fragment")
	}

	if c.Workers <= 0 || c.Workers > 4096 {
		return fmt.Errorf("workers must be between 1 and 4096")
	}

	if c.Duration <= 0 {
		return fmt.Errorf("duration must be positive")
	}

	if c.Warmup < 0 {
		return fmt.Errorf("warmup cannot be negative")
	}

	if c.RequestTimeout <= 0 {
		return fmt.Errorf("request timeout must be positive")
	}

	if len(c.Queries) == 0 {
		return fmt.Errorf("at least one query is required")
	}

	for _, query := range c.Queries {
		if strings.TrimSpace(query) == "" {
			return fmt.Errorf("empty query")
		}
	}

	if c.Mode != "and" && c.Mode != "or" {
		return fmt.Errorf("invalid query mode")
	}

	switch c.Rank {
	case "bm25", "tfidf", "boolean":
	default:
		return fmt.Errorf("invalid ranking mode")
	}

	switch c.Strategy {
	case "auto", "reference", "daat":
	case "maxscore", "wand", "blockmax":
		if c.Mode != "or" ||
			c.Rank != "bm25" ||
			c.ExactCount {
			return fmt.Errorf("pruned retrieval requires non-exact OR BM25")
		}
	default:
		return fmt.Errorf("invalid retrieval strategy")
	}

	if c.Limit <= 0 || c.Limit > 100 {
		return fmt.Errorf("result limit must be between 1 and 100")
	}

	return nil
}

func (c Config) RequestURLs() []string {
	base := strings.TrimRight(c.BaseURL, "/")

	urls := make([]string, 0, len(c.Queries))

	for _, query := range c.Queries {
		params := url.Values{}

		params.Set("q", query)
		params.Set("lang", "en")
		params.Set("mode", c.Mode)
		params.Set("rank", c.Rank)
		params.Set("strategy", c.Strategy)
		params.Set("exact_count", strconv.FormatBool(c.ExactCount))
		params.Set("k", strconv.Itoa(c.Limit))

		urls = append(urls, base+"/search?"+params.Encode())
	}

	return urls
}
