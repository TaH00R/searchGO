package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"search-engine/internal/crawler"
	"strings"
	"time"
)

func run() (err error) {
	seed := flag.String("seed", "", "Starting URL")
	limit := flag.Int("limit", 100, "Maximum unique documents")
	depth := flag.Int("depth", 3, "Maximum crawl depth")
	delay := flag.Duration("delay", 2*time.Second, "Minimum request interval")
	attempts := flag.Int("attempts", 1000, "Maximum page attempts")
	discovered := flag.Int("frontier-limit", 50000, "Maximum discovered URLs")
	output := flag.String("output", "data/documents.jsonl", "Output file (overwritten)")
	agent := flag.String("agent", "MySearchBot/0.1", "Crawler User-Agent")
	token := flag.String("agent-token", "MySearchBot", "Robots product token")
	flag.Parse()
	if strings.TrimSpace(*seed) == "" {
		return fmt.Errorf("provide a seed using -seed")
	}
	normalized, err := crawler.NormalizeURL(*seed)
	if err != nil {
		return err
	}
	if *delay < time.Second || *limit <= 0 || *depth < 0 || *attempts <= 0 || *discovered <= 0 {
		return fmt.Errorf("invalid limits or delay below 1 second")
	}
	if strings.TrimSpace(*agent) == "" || strings.TrimSpace(*token) == "" {
		return fmt.Errorf("crawler identity required")
	}
	if err := os.MkdirAll(filepath.Dir(*output), 0755); err != nil {
		return err
	}
	fetcher := crawler.NewFetcher(10*time.Second, *agent, 5*1024*1024)
	robots := crawler.NewRobotsManager(*agent, *token, *delay)
	storage, err := crawler.NewStorage(*output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, storage.Close()) }()
	engine, err := crawler.NewCrawler(crawler.Config{Seeds: []string{normalized}, MaxPages: *limit, MaxDepth: *depth, MaxAttempts: *attempts, MaxDiscovered: *discovered}, fetcher, robots, storage)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	fmt.Printf("Starting crawler: %s (limit=%d, delay=%s)\n", normalized, *limit, *delay)
	stats, err := engine.Run(ctx)
	fmt.Printf("\n========== CRAWL REPORT ==========\nDiscovered: %d\nAttempted: %d\nDownloaded: %d\nStored: %d\nDuplicates: %d\nBlocked: %d\nFailed: %d\nEmpty pages: %d\nBytes downloaded: %d\nDuration: %s\nThroughput: %.2f pages/sec\nOutput: %s\n==================================\n", stats.Discovered, stats.Attempted, stats.Downloaded, stats.Stored, stats.Duplicates, stats.Blocked, stats.Failed, stats.EmptyPages, stats.Bytes, stats.Duration(), stats.PagesPerSecond(), *output)
	if err != nil {
		return err
	}
	if stats.Stored < *limit {
		return fmt.Errorf("crawl ended before reaching target: %d/%d", stats.Stored, *limit)
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
