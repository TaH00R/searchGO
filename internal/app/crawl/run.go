package crawl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	corpus "search-engine/internal/corpus"
	crawler "search-engine/internal/crawl/engine"
	fetch "search-engine/internal/crawl/fetcher"
	frontierdb "search-engine/internal/crawl/frontier"
	robotrules "search-engine/internal/crawl/robots"
	"search-engine/internal/dashboard"
	"search-engine/internal/urlutil"
)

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

type Options struct {
	Seeds            []string
	SeedFile         string
	Limit            int
	Depth            int
	Delay            time.Duration
	Attempts         int
	Discovered       int
	Workers          int
	QueueSize        int
	Timeout          time.Duration
	MaxConnections   int
	ProgressInterval time.Duration
	Output           string
	Agent            string
	Token            string
	FrontierMode     string
	FrontierDB       string
	EnableSitemaps   bool
	SitemapTimeout   time.Duration
	OriginLimit      int
	Resume           bool
	Interactive      bool
	DashboardEnabled bool
	DashboardPort    int
	DashboardHold    time.Duration
}

func Run(options Options, startContext func() (context.Context, context.CancelFunc)) (err error) {
	seeds := options.Seeds
	if options.DashboardHold < 0 {
		return fmt.Errorf("invalid dashboard hold duration")
	}
	if options.DashboardEnabled && (options.DashboardPort < 0 || options.DashboardPort > 65535) {
		return fmt.Errorf("invalid dashboard port")
	}
	mode := strings.ToLower(strings.TrimSpace(options.FrontierMode))
	if mode != "memory" && mode != "sqlite" {
		return fmt.Errorf("unsupported frontier backend: %q", mode)
	}
	if options.Resume && mode != "sqlite" {
		return fmt.Errorf("-resume requires -frontier sqlite")
	}
	if strings.TrimSpace(options.Output) == "" {
		return fmt.Errorf("empty output path")
	}
	if options.SitemapTimeout <= 0 || options.OriginLimit < 0 {
		return fmt.Errorf("invalid sitemap timeout or origin limit")
	}
	if mode == "sqlite" && strings.TrimSpace(options.FrontierDB) == "" {
		return fmt.Errorf("empty SQLite path")
	}

	if options.Limit <= 0 ||
		options.Depth < 0 ||
		options.Attempts <= 0 ||
		options.Discovered <= 0 ||
		options.Workers <= 0 ||
		options.QueueSize < 0 ||
		options.Timeout <= 0 ||
		options.MaxConnections <= 0 ||
		options.ProgressInterval < 0 {

		return fmt.Errorf("invalid crawler configuration")
	}

	if options.Delay < time.Second {
		return fmt.Errorf(
			"crawl delay must be at least 1 second",
		)
	}

	if strings.TrimSpace(options.Agent) == "" ||
		strings.TrimSpace(options.Token) == "" {

		return fmt.Errorf("crawler identity required")
	}

	if options.SeedFile != "" {
		fileSeeds, err := loadSeedFile(options.SeedFile)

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

	if len(normalizedSeeds) > options.Discovered {
		return fmt.Errorf(
			"seed count exceeds discovery limit",
		)
	}

	fetchConfig := fetch.DefaultFetcherConfig()

	fetchConfig.Timeout = options.Timeout
	fetchConfig.UserAgent = options.Agent
	fetchConfig.MaxConnsPerHost = options.MaxConnections
	fetchConfig.MaxIdleConnsPerHost = options.MaxConnections

	fetcher := fetch.NewFetcherWithConfig(
		fetchConfig,
	)

	defer fetcher.CloseIdleConnections()

	robots := robotrules.NewRobotsManager(
		options.Agent,
		options.Token,
		options.Delay,
	)

	defer robots.CloseIdleConnections()

	var dashboardEngine atomic.Pointer[crawler.Crawler]
	if options.DashboardEnabled {
		monitor, startErr := dashboard.Start(options.DashboardPort, func() dashboard.Snapshot {
			engine := dashboardEngine.Load()
			if engine == nil {
				return dashboard.Snapshot{State: "idle", Backend: mode, Workers: options.Workers, Limit: options.Limit}
			}
			return dashboardSnapshot(engine, mode, options.Workers, options.Limit)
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
		filepath.Dir(options.Output),
		0755,
	); err != nil {

		return err
	}

	ctx, stop := startContext()
	defer stop()

	if mode == "sqlite" {
		dbAbs, err := filepath.Abs(options.FrontierDB)
		if err != nil {
			return err
		}
		outAbs, err := filepath.Abs(options.Output)
		if err != nil {
			return err
		}
		for _, suffix := range []string{"", "-wal", "-shm", "-journal", ".lock"} {
			if strings.EqualFold(dbAbs+suffix, outAbs) || strings.EqualFold(dbAbs+suffix, outAbs+".lock") {
				return fmt.Errorf("output or output lock conflicts with SQLite database, sidecar or lock")
			}
		}
		dbLock, lockErr := acquireCrawlLock(options.FrontierDB)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, dbLock.Unlock()) }()
	}
	outputLock, err := acquireCrawlLock(options.Output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, outputLock.Unlock()) }()

	if mode == "sqlite" && !options.Resume {
		if err := requireAbsent(options.Output); err != nil {
			return err
		}
	}

	config := crawler.Config{
		Resume:                 options.Resume,
		ManagedCorpus:          mode == "sqlite",
		EnableSitemaps:         options.EnableSitemaps,
		SitemapTimeout:         options.SitemapTimeout,
		MaxDiscoveredPerOrigin: options.OriginLimit,
		Seeds:                  normalizedSeeds,
		MaxPages:               options.Limit,
		MaxDepth:               options.Depth,
		MaxAttempts:            options.Attempts,
		MaxDiscovered:          options.Discovered,
		Workers:                options.Workers,
		QueueSize:              options.QueueSize,
		ProgressInterval:       options.ProgressInterval,
		OnProgress:             func(stats crawler.CrawlStats) { printProgress(stats, options.Limit) },
	}
	fingerprint, err := crawler.CrawlConfigFingerprint(config)
	if err != nil {
		return err
	}

	var frontier frontierdb.TaskFrontier
	if options.Resume {
		frontier, err = openResumeFrontier(ctx, options.FrontierDB, config.MaxDiscovered)
	} else {
		frontier, err = openFrontier(ctx, mode, options.FrontierDB, config.MaxDiscovered)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, frontier.Close()) }()
	config.Frontier = frontier

	var storage *corpus.Storage
	switch {
	case options.Resume:
		sqliteFrontier := frontier.(*frontierdb.SQLiteFrontier)

		if err := sqliteFrontier.ValidateCorpus(ctx, options.Output, fingerprint); err != nil {
			return err
		}
		recovery, inspectErr := corpus.InspectDocumentStorage(options.Output)
		if inspectErr != nil {
			return inspectErr
		}
		if recovery.Documents > uint64(config.MaxPages) {
			return fmt.Errorf("document limit is below recovered document count")
		}
		storage, err = recoverCorpus(ctx, sqliteFrontier, options.Output, fingerprint)
	case mode == "sqlite":
		storage, err = corpus.NewExclusiveStorage(options.Output)
	default:
		storage, err = corpus.NewStorage(options.Output)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, storage.Close()) }()

	if mode == "sqlite" && !options.Resume {
		if err := frontier.(*frontierdb.SQLiteFrontier).BindCorpus(ctx, options.Output, fingerprint); err != nil {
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
	fmt.Printf("Resume:   %t\n", options.Resume)
	fmt.Printf("Sitemaps: %t\n", options.EnableSitemaps)
	if mode == "sqlite" {
		fmt.Printf("Database: %s\n", options.FrontierDB)
	}
	fmt.Printf("Seeds:    %d\n", len(normalizedSeeds))
	fmt.Printf("Workers:  %d\n", options.Workers)
	fmt.Printf("Limit:    %d\n", options.Limit)
	fmt.Printf("Depth:    %d\n", options.Depth)
	fmt.Printf("Delay:    %s\n", options.Delay)
	fmt.Printf("Output:   %s\n", options.Output)
	fmt.Println()

	dashboardEngine.Store(engine)

	controlCtx, cancelControls := context.WithCancel(ctx)
	defer cancelControls()
	if options.Interactive {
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

	printReport(stats, options.Output, options.Workers)
	if options.DashboardEnabled && options.DashboardHold > 0 {
		time.Sleep(options.DashboardHold)
	}

	if crawlErr != nil {
		if cancellationOnly(crawlErr) {
			fmt.Println("Crawl stopped gracefully")
			return nil
		}
		return crawlErr
	}

	if stats.TotalStored() < options.Limit {
		log.Printf(
			"Crawl exhausted before target: %d/%d",
			stats.TotalStored(),
			options.Limit,
		)
	}

	return nil
}
