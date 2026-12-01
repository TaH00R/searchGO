package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"search-engine/internal/crawler"
)

type seedList []string

func (s *seedList) String() string {
	return strings.Join(*s, ", ")
}

func (s *seedList) Set(value string) error {
	value = strings.TrimSpace(value)

	if value == "" {
		return fmt.Errorf("empty seed URL")
	}

	*s = append(*s, value)

	return nil
}

func loadSeedFile(path string) ([]string, error) {
	file, err := os.Open(path)

	if err != nil {
		return nil, err
	}

	defer file.Close()

	var seeds []string

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" ||
			strings.HasPrefix(line, "#") {

			continue
		}

		seeds = append(seeds, line)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return seeds, nil
}

func normalizeSeeds(
	seeds []string,
) ([]string, error) {
	seen := make(map[string]struct{})

	normalized := make([]string, 0, len(seeds))

	for _, seed := range seeds {
		url, err := crawler.NormalizeURL(seed)

		if err != nil {
			return nil, fmt.Errorf(
				"invalid seed %q: %w",
				seed,
				err,
			)
		}

		if _, exists := seen[url]; exists {
			continue
		}

		seen[url] = struct{}{}

		normalized = append(normalized, url)
	}

	return normalized, nil
}

func printProgress(
	stats crawler.CrawlStats,
	limit int,
) {
	percentage := float64(stats.Stored) /
		float64(limit) * 100

	log.Printf(
		"[PROGRESS] %.1f%% | "+
			"stored=%d/%d | "+
			"discovered=%d | "+
			"attempted=%d | "+
			"failed=%d | "+
			"%.2f pages/sec | "+
			"elapsed=%s",
		percentage,
		stats.Stored,
		limit,
		stats.Discovered,
		stats.Attempted,
		stats.Failed,
		stats.PagesPerSecond(),
		stats.Duration().Round(time.Second),
	)
}

func printReport(
	stats crawler.CrawlStats,
	output string,
	workers int,
) {
	fmt.Println()
	fmt.Println("========== CRAWL REPORT ==========")

	fmt.Printf("Workers:          %d\n", workers)
	fmt.Printf("Discovered:       %d\n", stats.Discovered)
	fmt.Printf("Attempted:        %d\n", stats.Attempted)
	fmt.Printf("Downloaded:       %d\n", stats.Downloaded)
	fmt.Printf("Stored:           %d\n", stats.Stored)
	fmt.Printf("Duplicates:       %d\n", stats.Duplicates)
	fmt.Printf("Blocked:          %d\n", stats.Blocked)
	fmt.Printf("Failed:           %d\n", stats.Failed)
	fmt.Printf("Empty pages:      %d\n", stats.EmptyPages)
	fmt.Printf("Cancelled:        %d\n", stats.Cancelled)
	fmt.Printf("Retried: %d\n", stats.Retried)
	fmt.Printf("Retry exhausted: %d\n", stats.RetryExhausted)
	fmt.Printf("Traps rejected: %d\n", stats.TrapRejected)
	fmt.Printf("Budget rejected: %d\n", stats.OriginBudgetRejected)
	fmt.Printf("Sitemaps fetched: %d\n", stats.SitemapsFetched)
	fmt.Printf("Sitemaps failed: %d\n", stats.SitemapsFailed)
	fmt.Printf("Sitemaps blocked: %d\n", stats.SitemapsBlocked)
	fmt.Printf("Sitemaps retried: %d\n", stats.SitemapsRetried)
	fmt.Printf("Sitemap URLs: %d\n", stats.SitemapURLsAdded)

	fmt.Printf(
		"Bytes downloaded: %d\n",
		stats.Bytes,
	)

	fmt.Printf(
		"Data downloaded:  %.2f MiB\n",
		float64(stats.Bytes)/(1024*1024),
	)

	fmt.Printf(
		"Duration:         %s\n",
		stats.Duration(),
	)

	fmt.Printf(
		"Throughput:       %.2f pages/sec\n",
		stats.PagesPerSecond(),
	)

	fmt.Printf("Output:           %s\n", output)

	fmt.Println("==================================")
}

func run() (err error) {
	var seeds seedList

	flag.Var(
		&seeds,
		"seed",
		"Starting URL (repeatable)",
	)

	seedFile := flag.String(
		"seed-file",
		"",
		"File containing seed URLs",
	)

	limit := flag.Int(
		"limit",
		100,
		"Maximum unique documents",
	)

	depth := flag.Int(
		"depth",
		3,
		"Maximum crawl depth",
	)

	delay := flag.Duration(
		"delay",
		2*time.Second,
		"Minimum request interval",
	)

	attempts := flag.Int(
		"attempts",
		1000,
		"Maximum crawl attempts",
	)

	discovered := flag.Int(
		"frontier-limit",
		50000,
		"Maximum discovered URLs",
	)

	workers := flag.Int(
		"workers",
		8,
		"Number of concurrent workers",
	)

	queueSize := flag.Int(
		"queue-size",
		0,
		"Channel capacity (0 = automatic)",
	)

	timeout := flag.Duration(
		"timeout",
		15*time.Second,
		"HTTP request timeout",
	)

	maxConnections := flag.Int(
		"max-conns-per-host",
		4,
		"Maximum HTTP connections per host",
	)

	progressInterval := flag.Duration(
		"progress",
		2*time.Second,
		"Progress interval (0 = disabled)",
	)

	output := flag.String(
		"output",
		"data/documents.jsonl",
		"Output file (overwritten)",
	)

	agent := flag.String(
		"agent",
		"MySearchBot/0.1",
		"Crawler User-Agent",
	)

	token := flag.String(
		"agent-token",
		"MySearchBot",
		"Robots product token",
	)

	frontierMode := flag.String("frontier", "memory", "Frontier backend (memory or sqlite)")
	frontierDB := flag.String("frontier-db", "data/frontier.db", "SQLite frontier database path")
	enableSitemaps := flag.Bool("sitemaps", false, "Enable sitemap discovery")
	sitemapTimeout := flag.Duration("sitemap-timeout", 30*time.Second, "Sitemap timeout per origin")
	originLimit := flag.Int("origin-limit", 0, "Maximum discovered URLs per origin (0 = unlimited)")
	flag.Parse()
	mode := strings.ToLower(strings.TrimSpace(*frontierMode))
	if mode != "memory" && mode != "sqlite" {
		return fmt.Errorf("unsupported frontier backend: %q", mode)
	}
	if *sitemapTimeout <= 0 || *originLimit < 0 {
		return fmt.Errorf("invalid sitemap timeout or origin limit")
	}
	if mode == "sqlite" && strings.TrimSpace(*frontierDB) == "" {
		return fmt.Errorf("empty SQLite path")
	}

	if *limit <= 0 ||
		*depth < 0 ||
		*attempts <= 0 ||
		*discovered <= 0 ||
		*workers <= 0 ||
		*queueSize < 0 ||
		*timeout <= 0 ||
		*maxConnections <= 0 ||
		*progressInterval < 0 {

		return fmt.Errorf("invalid crawler configuration")
	}

	if *delay < time.Second {
		return fmt.Errorf(
			"crawl delay must be at least 1 second",
		)
	}

	if strings.TrimSpace(*agent) == "" ||
		strings.TrimSpace(*token) == "" {

		return fmt.Errorf("crawler identity required")
	}

	if *seedFile != "" {
		fileSeeds, err := loadSeedFile(*seedFile)

		if err != nil {
			return fmt.Errorf(
				"loading seed file: %w",
				err,
			)
		}

		seeds = append(seeds, fileSeeds...)
	}

	if len(seeds) == 0 {
		return fmt.Errorf(
			"provide at least one -seed or -seed-file",
		)
	}

	normalizedSeeds, err := normalizeSeeds(seeds)

	if err != nil {
		return err
	}

	if len(normalizedSeeds) > *discovered {
		return fmt.Errorf(
			"seed count exceeds discovery limit",
		)
	}

	fetchConfig := crawler.DefaultFetcherConfig()

	fetchConfig.Timeout = *timeout
	fetchConfig.UserAgent = *agent
	fetchConfig.MaxConnsPerHost = *maxConnections
	fetchConfig.MaxIdleConnsPerHost = *maxConnections

	fetcher := crawler.NewFetcherWithConfig(
		fetchConfig,
	)

	defer fetcher.CloseIdleConnections()

	robots := crawler.NewRobotsManager(
		*agent,
		*token,
		*delay,
	)

	defer robots.CloseIdleConnections()

	if err := os.MkdirAll(
		filepath.Dir(*output),
		0755,
	); err != nil {

		return err
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)

	defer stop()

	go func() {
		<-ctx.Done()
		stop()
	}()

	if mode == "sqlite" {
		if err := requireAbsent(*output); err != nil {
			return err
		}
		dbAbs, err := filepath.Abs(*frontierDB)
		if err != nil {
			return err
		}
		outAbs, err := filepath.Abs(*output)
		if err != nil {
			return err
		}
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			if strings.EqualFold(dbAbs+suffix, outAbs) {
				return fmt.Errorf("output conflicts with SQLite database or sidecar")
			}
		}
	}
	frontier, err := openFrontier(ctx, mode, *frontierDB, *discovered)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, frontier.Close()) }()
	var storage *crawler.Storage
	if mode == "sqlite" {
		storage, err = crawler.NewExclusiveStorage(*output)
	} else {
		storage, err = crawler.NewStorage(*output)
	}

	if err != nil {
		return err
	}

	defer func() {
		err = errors.Join(
			err,
			storage.Close(),
		)
	}()

	config := crawler.Config{
		Frontier:               frontier,
		EnableSitemaps:         *enableSitemaps,
		SitemapTimeout:         *sitemapTimeout,
		MaxDiscoveredPerOrigin: *originLimit,
		Seeds:                  normalizedSeeds,
		MaxPages:               *limit,
		MaxDepth:               *depth,
		MaxAttempts:            *attempts,
		MaxDiscovered:          *discovered,
		Workers:                *workers,
		QueueSize:              *queueSize,
		ProgressInterval:       *progressInterval,

		OnProgress: func(stats crawler.CrawlStats) {
			printProgress(stats, *limit)
		},
	}

	engine, err := crawler.NewCrawler(
		config,
		fetcher,
		robots,
		storage,
	)

	if err != nil {
		return err
	}

	fmt.Println("Starting concurrent crawler")
	fmt.Printf("Frontier: %s\n", mode)
	fmt.Printf("Sitemaps: %t\n", *enableSitemaps)
	if mode == "sqlite" {
		fmt.Printf("Database: %s\n", *frontierDB)
	}
	fmt.Printf("Seeds:    %d\n", len(normalizedSeeds))
	fmt.Printf("Workers:  %d\n", *workers)
	fmt.Printf("Limit:    %d\n", *limit)
	fmt.Printf("Depth:    %d\n", *depth)
	fmt.Printf("Delay:    %s\n", *delay)
	fmt.Printf("Output:   %s\n", *output)
	fmt.Println()

	stats, crawlErr := engine.Run(ctx)

	printReport(stats, *output, *workers)

	if crawlErr != nil {
		return crawlErr
	}

	if stats.Stored < *limit {
		log.Printf(
			"Crawl exhausted before target: %d/%d",
			stats.Stored,
			*limit,
		)
	}

	return nil
}

func main() {
	if err := run(); err != nil {
		log.Printf("Crawler stopped: %v", err)
		os.Exit(1)
	}
}
