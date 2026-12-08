package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"search-engine/internal/app/loadtest"
)

func main() {
	cfg := loadtest.DefaultConfig()

	flag.StringVar(
		&cfg.BaseURL,
		"url",
		cfg.BaseURL,
		"SearchGO server base URL",
	)

	flag.IntVar(
		&cfg.Workers,
		"workers",
		cfg.Workers,
		"Concurrent HTTP workers",
	)

	flag.DurationVar(
		&cfg.Duration,
		"duration",
		cfg.Duration,
		"Benchmark measurement duration",
	)

	flag.DurationVar(
		&cfg.Warmup,
		"warmup",
		cfg.Warmup,
		"Benchmark warmup duration",
	)

	flag.DurationVar(
		&cfg.RequestTimeout,
		"timeout",
		cfg.RequestTimeout,
		"Client request timeout",
	)

	flag.StringVar(
		&cfg.Mode,
		"mode",
		cfg.Mode,
		"Query mode: and, or",
	)

	flag.StringVar(
		&cfg.Rank,
		"rank",
		cfg.Rank,
		"Ranking: bm25, tfidf, boolean",
	)

	flag.StringVar(
		&cfg.Strategy,
		"strategy",
		cfg.Strategy,
		"Retrieval strategy",
	)

	flag.BoolVar(
		&cfg.ExactCount,
		"exact-count",
		cfg.ExactCount,
		"Require exact match counts",
	)

	flag.IntVar(
		&cfg.Limit,
		"k",
		cfg.Limit,
		"Maximum search results",
	)

	flag.BoolVar(
		&cfg.KeepAlive,
		"keep-alive",
		cfg.KeepAlive,
		"Enable persistent HTTP connections",
	)

	queries := flag.String(
		"queries",
		strings.Join(cfg.Queries, "|"),
		"Pipe-separated search queries",
	)

	output := flag.String(
		"output",
		"",
		"Optional JSON report path",
	)

	flag.Parse()

	cfg.Queries = strings.Split(*queries, "|")

	for i := range cfg.Queries {
		cfg.Queries[i] = strings.TrimSpace(cfg.Queries[i])
	}

	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}

	fmt.Printf(
		"Running benchmark: workers=%d warmup=%s duration=%s\n",
		cfg.Workers,
		cfg.Warmup,
		cfg.Duration,
	)

	result, err := loadtest.Run(cfg)

	if err != nil {
		log.Fatal(err)
	}

	loadtest.PrintReport(os.Stdout, result)

	if *output != "" {
		if err := loadtest.SaveJSON(*output, result); err != nil {
			log.Fatal(err)
		}

		fmt.Printf("Report saved: %s\n", *output)
	}

	if result.Successful == 0 {
		os.Exit(1)
	}
}
