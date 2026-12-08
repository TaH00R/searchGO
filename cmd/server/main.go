package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"search-engine/internal/app/search"
	"search-engine/internal/app/server"
)

func main() {
	serverConfig := server.DefaultConfig()
	engineConfig := search.DefaultEngineConfig()

	indexPath := flag.String(
		"index",
		"data/index/ag-news.sgidx",
		"Path to the saved index",
	)

	reloadPath := flag.String(
		"reload-index",
		"",
		"Configured replacement index path",
	)

	flag.StringVar(
		&serverConfig.Address,
		"addr",
		serverConfig.Address,
		"HTTP listen address",
	)

	flag.Float64Var(
		&engineConfig.BM25.K1,
		"k1",
		engineConfig.BM25.K1,
		"BM25 frequency saturation",
	)

	flag.Float64Var(
		&engineConfig.BM25.B,
		"b",
		engineConfig.BM25.B,
		"BM25 length normalization",
	)

	flag.IntVar(
		&engineConfig.Planner.BlockSize,
		"block-size",
		engineConfig.Planner.BlockSize,
		"Postings per score block",
	)

	flag.IntVar(
		&serverConfig.MaxResults,
		"max-results",
		serverConfig.MaxResults,
		"Maximum results per query",
	)

	flag.IntVar(
		&serverConfig.MaxQueryBytes,
		"max-query-bytes",
		serverConfig.MaxQueryBytes,
		"Maximum query size in bytes",
	)

	flag.IntVar(
		&serverConfig.MaxConcurrentSearches,
		"max-concurrent-searches",
		serverConfig.MaxConcurrentSearches,
		"Maximum simultaneous search requests",
	)

	flag.DurationVar(
		&serverConfig.QueryTimeout,
		"query-timeout",
		serverConfig.QueryTimeout,
		"Maximum search execution duration",
	)

	flag.DurationVar(
		&serverConfig.ShutdownTimeout,
		"shutdown-timeout",
		serverConfig.ShutdownTimeout,
		"Graceful shutdown timeout",
	)

	flag.Parse()

	if err := serverConfig.Validate(); err != nil {
		log.Fatal(err)
	}

	if *reloadPath == "" {
		*reloadPath = *indexPath
	}

	reloadConfig := server.ReloadConfig{
		IndexPath:    *reloadPath,
		Token:        os.Getenv("SEARCHGO_ADMIN_TOKEN"),
		EngineConfig: engineConfig,
	}

	if err := reloadConfig.Validate(); err != nil {
		log.Fatal(err)
	}

	log.Printf("Loading index: %s", *indexPath)

	engine, initialization, err := search.LoadEngine(
		*indexPath,
		engineConfig,
	)

	if err != nil {
		log.Fatal(err)
	}

	stats := engine.Stats()

	log.Printf("Documents: %d", stats.Documents)
	log.Printf("Vocabulary: %d", stats.Vocabulary)
	log.Printf("Index load: %s", initialization.LoadDuration)
	log.Printf("Initialization: %s", initialization.InitDuration)

	log.Printf(
		"Maximum concurrent searches: %d",
		serverConfig.MaxConcurrentSearches,
	)

	log.Printf(
		"Query timeout: %s",
		serverConfig.QueryTimeout,
	)

	s, err := server.NewWithReload(
		engine,
		serverConfig,
		reloadConfig,
	)

	if err != nil {
		log.Fatal(err)
	}

	if reloadConfig.Enabled() {
		log.Printf(
			"Administrative reload enabled: %s",
			reloadConfig.IndexPath,
		)
	} else {
		log.Println("Administrative reload disabled")
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	log.Printf(
		"SearchGO listening on http://%s",
		serverConfig.Address,
	)

	if err := s.Run(ctx); err != nil {
		log.Fatal(err)
	}

	log.Println("SearchGO stopped")
}
