package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"search-engine/internal/app/crawl"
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

func run() error {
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
	return crawl.Run(crawl.Options{
		Seeds:            seeds,
		SeedFile:         *seedFile,
		Limit:            *limit,
		Depth:            *depth,
		Delay:            *delay,
		Attempts:         *attempts,
		Discovered:       *discovered,
		Workers:          *workers,
		QueueSize:        *queueSize,
		Timeout:          *timeout,
		MaxConnections:   *maxConnections,
		ProgressInterval: *progressInterval,
		Output:           *output,
		Agent:            *agent,
		Token:            *token,
		FrontierMode:     *frontierMode,
		FrontierDB:       *frontierDB,
		EnableSitemaps:   *enableSitemaps,
		SitemapTimeout:   *sitemapTimeout,
		OriginLimit:      *originLimit,
		Resume:           *resume,
		Interactive:      *interactive,
		DashboardEnabled: *dashboardEnabled,
		DashboardPort:    *dashboardPort,
		DashboardHold:    *dashboardHold,
	}, interruptContext)
}

func interruptContext() (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)

	go func() {
		<-ctx.Done()
		stop()
	}()

	return ctx, stop
}

func main() {
	if err := run(); err != nil {
		log.Printf("Crawler stopped: %v", err)
		os.Exit(1)
	}
}
