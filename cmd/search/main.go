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
	opts index.AdaptiveSearchOptions,
	cfg index.BM25Config,
	plannerCfg index.PlannerConfig,
) error {
	if err := opts.SearchOptions.Validate(); err != nil {
		return err
	}

	if err := cfg.Validate(); err != nil {
		return err
	}

	if err := plannerCfg.Validate(); err != nil {
		return err
	}

	totalStart := time.Now()

	loadStart := time.Now()

	idx, analyzerConfig, err := index.LoadFile(path)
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

	adaptive, err := index.NewAdaptiveRanker(
		ranker,
		plannerCfg,
	)
	if err != nil {
		return err
	}

	initDuration := time.Since(initStart)

	analysisStart := time.Now()

	terms := processor.AnalyzeQuery(
		query,
		language,
	)

	if len(terms) == 0 {
		return fmt.Errorf(
			"query contains no searchable terms",
		)
	}

	analysisDuration := time.Since(analysisStart)

	queryStart := time.Now()

	response, err := adaptive.Execute(
		terms,
		opts,
	)
	if err != nil {
		return err
	}

	queryDuration := time.Since(queryStart)
	totalDuration := time.Since(totalStart)

	features := response.Plan.Features

	fmt.Println("========== SEARCH REPORT ==========")
	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Terms: %v\n", terms)
	fmt.Printf("Mode: %s\n", opts.Mode)
	fmt.Printf("Ranking: %s\n", opts.Rank)
	fmt.Printf("Strategy: %s\n", response.Plan.Strategy)
	fmt.Printf("Plan reason: %s\n", response.Plan.Reason)
	fmt.Printf("Index documents: %d\n", idx.DocumentCount())
	fmt.Printf("Vocabulary: %d\n", idx.VocabularySize())
	fmt.Printf("Active terms: %d\n", features.ActiveTerms)
	fmt.Printf("Missing terms: %d\n", features.MissingTerms)
	fmt.Printf("Relevant postings: %d\n", features.TotalPostings)
	fmt.Printf("DF ratio: %.2f\n", features.DFRatio)

	fmt.Println("\n========== PERFORMANCE ==========")
	fmt.Printf("Index load: %s\n", loadDuration)
	fmt.Printf("Initialization: %s\n", initDuration)
	fmt.Printf("Query analysis: %s\n", analysisDuration)
	fmt.Printf("Query execution: %s\n", queryDuration)
	fmt.Printf("Warm search: %s\n", analysisDuration+queryDuration)
	fmt.Printf("Total internal latency: %s\n", totalDuration)
	fmt.Println("=================================")

	if response.TotalMatchesExact {
		fmt.Printf(
			"Found %d matches\n",
			response.TotalMatches,
		)

		if response.DocumentsScored >= 0 &&
			response.TotalMatches > 0 {
			pruning := 100 * (1 - float64(response.DocumentsScored)/
				float64(response.TotalMatches))

			fmt.Printf(
				"Pruned evaluations: %.2f%%\n",
				pruning,
			)
		}
	} else {
		fmt.Println("Total matches: not computed")
	}

	if response.DocumentsScored >= 0 {
		fmt.Printf(
			"Documents scored: %d\n",
			response.DocumentsScored,
		)
	}

	fmt.Printf(
		"Showing %d results\n",
		len(response.Results),
	)

	fmt.Println("===================================")

	for i, result := range response.Results {
		doc, ok := idx.Document(result.DocID)

		if !ok {
			continue
		}

		fmt.Printf("\n%d. %s\n", i+1, doc.Title)
		fmt.Printf("   Score: %.6f\n", result.Score)
		fmt.Printf("   Document ID: %d\n", result.DocID)

		if doc.URL != "" {
			fmt.Printf("   URL: %s\n", doc.URL)
		}
	}

	return nil
}

func main() {
	defaults := index.DefaultAdaptiveSearchOptions()
	bm25 := index.DefaultBM25Config()
	planner := index.DefaultPlannerConfig()

	path := flag.String(
		"index",
		"data/index/search.sgidx",
		"Path to the saved SGIDX or GOB index",
	)

	query := flag.String(
		"q",
		"",
		"Search query",
	)

	mode := flag.String(
		"mode",
		defaults.Mode,
		"Query mode: and, or",
	)

	rank := flag.String(
		"rank",
		defaults.Rank,
		"Ranking: bm25, tfidf, boolean",
	)

	limit := flag.Int(
		"k",
		defaults.Limit,
		"Maximum returned results",
	)

	language := flag.String(
		"lang",
		"en",
		"Query language",
	)

	k1 := flag.Float64(
		"k1",
		bm25.K1,
		"BM25 frequency saturation",
	)

	b := flag.Float64(
		"b",
		bm25.B,
		"BM25 length normalization",
	)

	strategy := flag.String(
		"strategy",
		string(defaults.Strategy),
		"Retrieval: auto, reference, daat, maxscore, wand, blockmax",
	)

	exactCount := flag.Bool(
		"exact-count",
		defaults.RequireExactCount,
		"Require exact total match count",
	)

	blockSize := flag.Int(
		"block-size",
		planner.BlockSize,
		"Postings per score block",
	)

	flag.Parse()

	opts := index.AdaptiveSearchOptions{
		SearchOptions: index.SearchOptions{
			Mode:  *mode,
			Rank:  *rank,
			Limit: *limit,
		},
		Strategy:          index.RetrievalStrategy(*strategy),
		RequireExactCount: *exactCount,
	}

	cfg := index.BM25Config{
		K1: *k1,
		B:  *b,
	}

	planner.BlockSize = *blockSize

	if err := run(
		*path,
		*query,
		*language,
		opts,
		cfg,
		planner,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
