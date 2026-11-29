package crawler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	Seeds          []string
	AllowedOrigins []string
	MaxPages       int
	MaxDepth       int
	MaxAttempts    int
	MaxDiscovered  int
}

type CrawlStats struct {
	Discovered int
	Attempted  int
	Downloaded int
	Stored     int
	Duplicates int
	Blocked    int
	Failed     int
	EmptyPages int
	Bytes      int64
	StartedAt  time.Time
	FinishedAt time.Time
}

type Crawler struct {
	config   Config
	fetcher  *Fetcher
	robots   *RobotsManager
	frontier *Frontier
	storage  *Storage

	allowedOrigins map[string]struct{}
	blockedOrigins map[string]struct{}
}

func getOrigin(targetURL string) (string, error) {
	normalized, err := NormalizeURL(targetURL)
	if err != nil {
		return "", err
	}

	u, err := url.Parse(normalized)
	if err != nil {
		return "", err
	}

	return u.Scheme + "://" + u.Host, nil
}

func (c *Crawler) InScope(targetURL string) bool {
	origin, err := getOrigin(targetURL)
	if err != nil {
		return false
	}

	_, exists := c.allowedOrigins[origin]

	return exists
}

func NewCrawler(
	config Config,
	fetcher *Fetcher,
	robots *RobotsManager,
	storage *Storage,
) (*Crawler, error) {

	if len(config.Seeds) == 0 {
		return nil, fmt.Errorf("no seed URLs provided")
	}

	if config.MaxPages <= 0 ||
		config.MaxDepth < 0 ||
		config.MaxAttempts <= 0 ||
		config.MaxDiscovered <= 0 {
		return nil, fmt.Errorf("invalid crawl limits")
	}

	c := &Crawler{
		config:   config,
		fetcher:  fetcher,
		robots:   robots,
		storage:  storage,
		frontier: NewFrontier(),

		allowedOrigins: make(map[string]struct{}),
		blockedOrigins: make(map[string]struct{}),
	}

	origins := config.AllowedOrigins

	if len(origins) == 0 {
		origins = config.Seeds
	}

	for _, raw := range origins {
		origin, err := getOrigin(raw)
		if err != nil {
			return nil, err
		}

		c.allowedOrigins[origin] = struct{}{}
	}

	for _, seed := range config.Seeds {
		normalized, err := NormalizeURL(seed)
		if err != nil {
			return nil, err
		}

		if !c.InScope(normalized) {
			return nil, fmt.Errorf(
				"seed outside crawl scope: %s",
				normalized,
			)
		}

		if c.frontier.Discovered() >= config.MaxDiscovered {
			return nil, fmt.Errorf("too many seed URLs")
		}

		c.frontier.Push(CrawlTask{
			URL:   normalized,
			Depth: 0,
		})
	}

	return c, nil
}

func (c *Crawler) discoverLinks(links []string, depth int) {
	if depth > c.config.MaxDepth {
		return
	}
	for _, link := range links {
		if c.frontier.Discovered() >= c.config.MaxDiscovered {
			break
		}
		if !c.InScope(link) {
			continue
		}
		origin, err := getOrigin(link)
		if err != nil {
			continue
		}
		if _, blocked := c.blockedOrigins[origin]; blocked {
			continue
		}
		c.frontier.Push(CrawlTask{URL: link, Depth: depth})
	}
}

// Run processes the frontier sequentially and flushes the output on exit.
func (c *Crawler) Run(ctx context.Context) (stats CrawlStats, err error) {
	stats.StartedAt = time.Now()
	defer func() {
		err = errors.Join(err, c.storage.Flush())
		stats.FinishedAt = time.Now()
		stats.Discovered = c.frontier.Discovered()
	}()
	for !c.frontier.Empty() && stats.Stored < c.config.MaxPages && stats.Attempted < c.config.MaxAttempts {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		task, ok := c.frontier.Pop()
		if !ok {
			break
		}
		stats.Attempted++
		origin, err := getOrigin(task.URL)
		if err != nil || !c.InScope(task.URL) {
			stats.Blocked++
			continue
		}
		if _, blocked := c.blockedOrigins[origin]; blocked {
			stats.Blocked++
			continue
		}
		allowed, err := c.robots.Allowed(task.URL)
		if err != nil {
			stats.Blocked++
			c.blockedOrigins[origin] = struct{}{}
			log.Printf("[ROBOTS] %s: %v", origin, err)
			continue
		}
		if !allowed {
			stats.Blocked++
			continue
		}
		if err := c.robots.Wait(task.URL); err != nil {
			stats.Failed++
			continue
		}
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		result, err := c.fetcher.FetchContext(ctx, task.URL)
		if err != nil {
			if ctx.Err() != nil {
				return stats, ctx.Err()
			}
			stats.Failed++
			var statusErr *HTTPStatusError
			if errors.As(err, &statusErr) && (statusErr.StatusCode == http.StatusTooManyRequests || statusErr.StatusCode == http.StatusServiceUnavailable) {
				c.blockedOrigins[origin] = struct{}{}
			}
			log.Printf("[FAILED] %s: %v", task.URL, err)
			continue
		}
		stats.Downloaded++
		stats.Bytes += int64(len(result.Body))
		parsed, err := Parse(result.Body)
		if err != nil {
			stats.Failed++
			continue
		}
		links := ProcessLinks(result.FinalURL, parsed.Links)
		c.discoverLinks(links, task.Depth+1)
		if strings.TrimSpace(parsed.Text) == "" {
			stats.EmptyPages++
			continue
		}
		doc := Document{URL: result.FinalURL, Title: parsed.Title, Description: parsed.Description, Text: parsed.Text, Links: links, Depth: task.Depth, FetchedAt: result.FetchedAt, Size: len(result.Body)}
		saved, err := c.storage.Save(doc)
		if err != nil {
			return stats, fmt.Errorf("saving document: %w", err)
		}
		if !saved {
			stats.Duplicates++
			continue
		}
		stats.Stored++
		log.Printf("[%d/%d] depth=%d | %s", stats.Stored, c.config.MaxPages, task.Depth, doc.URL)
	}
	return stats, ctx.Err()
}
func (s CrawlStats) Duration() time.Duration { return s.FinishedAt.Sub(s.StartedAt) }
func (s CrawlStats) PagesPerSecond() float64 {
	if s.Duration() <= 0 {
		return 0
	}
	return float64(s.Stored) / s.Duration().Seconds()
}
