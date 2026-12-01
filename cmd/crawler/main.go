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
	"sync/atomic"
	"time"

	"search-engine/internal/crawler"
	"search-engine/internal/dashboard"
	fetch "search-engine/internal/fetcher"
	frontierdb "search-engine/internal/frontier"
	robotrules "search-engine/internal/robots"
	corpus "search-engine/internal/storage"
	"search-engine/internal/urlutil"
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
		url, err := urlutil.NormalizeURL(seed)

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
	percentage := float64(stats.TotalStored()) /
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
		stats.TotalStored(),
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
	fmt.Printf("Recovered:        %d\n", stats.Recovered)
	fmt.Printf("Total corpus:     %d\n", stats.TotalStored())
	fmt.Printf("Duplicates:       %d\n", stats.Duplicates)
	fmt.Printf("Blocked:          %d\n", stats.Blocked)
	fmt.Printf("Failed:           %d\n", stats.Failed)
	fmt.Printf("Empty pages:      %d\n", stats.EmptyPages)
	fmt.Printf("Cancelled:        %d\n", stats.Cancelled)
	fmt.Printf("Retried: %d\n", stats.Retried)
	fmt.Printf("Redirected: %d\n", stats.Redirected)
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
		"Maximum unique documents in total corpus",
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
		"Maximum crawl attempts per session",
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
		"Output file (memory overwrites; SQLite creates or resumes)",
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
	resume := flag.Bool("resume", false, "Resume an existing persistent crawl")
	interactive := flag.Bool("interactive", false, "Enable interactive crawler controls")
	dashboardEnabled := flag.Bool("dashboard", false, "Serve the live local dashboard")
	dashboardPort := flag.Int("dashboard-port", 0, "Dashboard port (0 = automatic)")
	dashboardHold := flag.Duration("dashboard-hold", 3*time.Second, "Keep final dashboard available after crawl")
	flag.Parse()
	if *dashboardHold < 0 {
		return fmt.Errorf("invalid dashboard hold duration")
	}
	if *dashboardEnabled && (*dashboardPort < 0 || *dashboardPort > 65535) {
		return fmt.Errorf("invalid dashboard port")
	}
	mode := strings.ToLower(strings.TrimSpace(*frontierMode))
	if mode != "memory" && mode != "sqlite" {
		return fmt.Errorf("unsupported frontier backend: %q", mode)
	}
	if *resume && mode != "sqlite" {
		return fmt.Errorf("-resume requires -frontier sqlite")
	}
	if strings.TrimSpace(*output) == "" {
		return fmt.Errorf("empty output path")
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

	fetchConfig := fetch.DefaultFetcherConfig()

	fetchConfig.Timeout = *timeout
	fetchConfig.UserAgent = *agent
	fetchConfig.MaxConnsPerHost = *maxConnections
	fetchConfig.MaxIdleConnsPerHost = *maxConnections

	fetcher := fetch.NewFetcherWithConfig(
		fetchConfig,
	)

	defer fetcher.CloseIdleConnections()

	robots := robotrules.NewRobotsManager(
		*agent,
		*token,
		*delay,
	)

	defer robots.CloseIdleConnections()

	var dashboardEngine atomic.Pointer[crawler.Crawler]
	if *dashboardEnabled {
		monitor, startErr := dashboard.Start(*dashboardPort, func() dashboard.Snapshot {
			engine := dashboardEngine.Load()
			if engine == nil {
				return dashboard.Snapshot{State: "idle", Backend: mode, Workers: *workers, Limit: *limit}
			}
			return dashboardSnapshot(engine, mode, *workers, *limit)
		}, func(action string) error {
			engine := dashboardEngine.Load()
			if engine == nil {
				return fmt.Errorf("crawler is initializing")
			}
			return applyControl(engine, action)
		})
		if startErr != nil {
			return fmt.Errorf("starting dashboard: %w", startErr)
		}
		defer func() { err = errors.Join(err, monitor.Close()) }()
		fmt.Printf("Dashboard: %s\n", monitor.URL())
	}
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
		dbAbs, err := filepath.Abs(*frontierDB)
		if err != nil {
			return err
		}
		outAbs, err := filepath.Abs(*output)
		if err != nil {
			return err
		}
		for _, suffix := range []string{"", "-wal", "-shm", "-journal", ".lock"} {
			if strings.EqualFold(dbAbs+suffix, outAbs) || strings.EqualFold(dbAbs+suffix, outAbs+".lock") {
				return fmt.Errorf("output or output lock conflicts with SQLite database, sidecar or lock")
			}
		}
		dbLock, lockErr := acquireCrawlLock(*frontierDB)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, dbLock.Unlock()) }()
	}
	outputLock, err := acquireCrawlLock(*output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, outputLock.Unlock()) }()

	if mode == "sqlite" && !*resume {
		if err := requireAbsent(*output); err != nil {
			return err
		}
	}

	config := crawler.Config{
		Resume:                 *resume,
		ManagedCorpus:          mode == "sqlite",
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
		OnProgress:             func(stats crawler.CrawlStats) { printProgress(stats, *limit) },
	}
	fingerprint, err := crawler.CrawlConfigFingerprint(config)
	if err != nil {
		return err
	}

	var frontier frontierdb.TaskFrontier
	if *resume {
		frontier, err = openResumeFrontier(ctx, *frontierDB, config.MaxDiscovered)
	} else {
		frontier, err = openFrontier(ctx, mode, *frontierDB, config.MaxDiscovered)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, frontier.Close()) }()
	config.Frontier = frontier

	var storage *corpus.Storage
	switch {
	case *resume:
		sqliteFrontier := frontier.(*frontierdb.SQLiteFrontier)

		if err := sqliteFrontier.ValidateCorpus(ctx, *output, fingerprint); err != nil {
			return err
		}
		recovery, inspectErr := corpus.InspectDocumentStorage(*output)
		if inspectErr != nil {
			return inspectErr
		}
		if recovery.Documents > uint64(config.MaxPages) {
			return fmt.Errorf("document limit is below recovered document count")
		}
		storage, err = recoverCorpus(ctx, sqliteFrontier, *output, fingerprint)
	case mode == "sqlite":
		storage, err = corpus.NewExclusiveStorage(*output)
	default:
		storage, err = corpus.NewStorage(*output)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, storage.Close()) }()

	if mode == "sqlite" && !*resume {
		if err := frontier.(*frontierdb.SQLiteFrontier).BindCorpus(ctx, *output, fingerprint); err != nil {
			return err
		}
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
	fmt.Printf("Resume:   %t\n", *resume)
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

	dashboardEngine.Store(engine)

	controlCtx, cancelControls := context.WithCancel(ctx)
	defer cancelControls()
	if *interactive {
		go func() {
			for {
				state, changed := engine.ObserveState()
				if state == crawler.StateFinished {
					return
				}
				if state != crawler.StateIdle {
					break
				}
				select {
				case <-controlCtx.Done():
					return
				case <-changed:
				}
			}
			runInteractiveControls(controlCtx, engine, os.Stdin, os.Stderr)
		}()
	}
	stats, crawlErr := engine.Run(ctx)
	cancelControls()

	printReport(stats, *output, *workers)
	if *dashboardEnabled && *dashboardHold > 0 {
		time.Sleep(*dashboardHold)
	}

	if crawlErr != nil {
		if cancellationOnly(crawlErr) {
			fmt.Println("Crawl stopped gracefully")
			return nil
		}
		return crawlErr
	}

	if stats.TotalStored() < *limit {
		log.Printf(
			"Crawl exhausted before target: %d/%d",
			stats.TotalStored(),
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
