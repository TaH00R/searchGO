package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"search-engine/internal/document"
	"search-engine/internal/index"
)

func run(
	path string,
	query string,
	language string,
	opts index.SearchOptions,
	cfg index.BM25Config,
) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	if err := cfg.Validate(); err != nil {
		return err
	}

	loadStart := time.Now()

	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open index: %w", err)
	}
	defer file.Close()

	idx, analyzerConfig, err := index.Load(file)
	if err != nil {
		return err
	}

	loadDuration := time.Since(loadStart)

	initStart := time.Now()

	processor := document.NewProcessor(analyzerConfig)

	ranker, err := index.NewBM25Ranker(idx, cfg)
	if err != nil {
		return err
	}

	initDuration := time.Since(initStart)

	queryStart := time.Now()

	terms := processor.AnalyzeQuery(query, language)
	if len(terms) == 0 {
		return fmt.Errorf("query contains no searchable terms")
	}

	response, err := ranker.Execute(terms, opts)
	if err != nil {
		return err
	}

	queryDuration := time.Since(queryStart)

	fmt.Println("========== SEARCH REPORT ==========")
	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Terms: %v\n", terms)
	fmt.Printf("Mode: %s\n", opts.Mode)
	fmt.Printf("Ranking: %s\n", opts.Rank)
	fmt.Printf("Index documents: %d\n", idx.DocumentCount())
	fmt.Printf("Index load: %s\n", loadDuration)
	fmt.Printf("Initialization: %s\n", initDuration)
	fmt.Printf("Query execution: %s\n", queryDuration)
	fmt.Printf("Found %d matches\n", response.TotalMatches)
	fmt.Printf("Showing %d results\n", len(response.Results))
	fmt.Println("===================================")

	for i, result := range response.Results {
		doc, ok := idx.Document(result.DocID)
		if !ok {
			continue
		}

		fmt.Printf(
			"\n%d. %s\n",
			i+1,
			doc.Title,
		)

		fmt.Printf("   Score: %.6f\n", result.Score)
		fmt.Printf("   Document ID: %d\n", result.DocID)

		if doc.URL != "" {
			fmt.Printf("   URL: %s\n", doc.URL)
		}
	}

	return nil
}

func main() {
	defaults := index.DefaultSearchOptions()
	bm25 := index.DefaultBM25Config()

	path := flag.String(
		"index",
		"data/index/search.gob",
		"Path to the saved index",
	)

	query := flag.String("q", "", "Search query")
	mode := flag.String("mode", defaults.Mode, "Query mode: and, or")
	rank := flag.String("rank", defaults.Rank, "Ranking: bm25, tfidf, boolean")
	limit := flag.Int("k", defaults.Limit, "Maximum returned results")
	language := flag.String("lang", "en", "Query language")
	k1 := flag.Float64("k1", bm25.K1, "BM25 frequency saturation")
	b := flag.Float64("b", bm25.B, "BM25 length normalization")

	flag.Parse()

	opts := index.SearchOptions{
		Mode:  *mode,
		Rank:  *rank,
		Limit: *limit,
	}

	cfg := index.BM25Config{
		K1: *k1,
		B:  *b,
	}

	if err := run(
		*path,
		*query,
		*language,
		opts,
		cfg,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
