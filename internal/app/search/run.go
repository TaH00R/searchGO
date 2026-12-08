package search

import (
	"fmt"
	"time"

	"search-engine/internal/retrieval"
)

type Options struct {
	Mode, Rank, Strategy string
	Limit, BlockSize     int
	K1, B                float64
	RequireExactCount    bool
}

func DefaultOptions() Options {
	search := retrieval.DefaultAdaptiveSearchOptions()
	bm25 := retrieval.DefaultBM25Config()
	planner := retrieval.DefaultPlannerConfig()

	return Options{
		Mode:              search.Mode,
		Rank:              search.Rank,
		Strategy:          string(search.Strategy),
		Limit:             search.Limit,
		BlockSize:         planner.BlockSize,
		K1:                bm25.K1,
		B:                 bm25.B,
		RequireExactCount: search.RequireExactCount,
	}
}

func Run(path, query, language string, options Options) error {
	opts := retrieval.AdaptiveSearchOptions{
		SearchOptions: retrieval.SearchOptions{
			Mode:  options.Mode,
			Rank:  options.Rank,
			Limit: options.Limit,
		},
		Strategy:          retrieval.RetrievalStrategy(options.Strategy),
		RequireExactCount: options.RequireExactCount,
	}

	if err := opts.SearchOptions.Validate(); err != nil {
		return err
	}

	config := DefaultEngineConfig()

	config.BM25.K1 = options.K1
	config.BM25.B = options.B
	config.Planner.BlockSize = options.BlockSize

	totalStart := time.Now()

	engine, initialization, err := LoadEngine(path, config)
	if err != nil {
		return err
	}

	response, err := engine.Search(query, language, opts)
	if err != nil {
		return err
	}

	totalDuration := time.Since(totalStart)

	stats := engine.Stats()
	features := response.Plan.Features

	fmt.Println("========== SEARCH REPORT ==========")
	fmt.Printf("Query: %s\n", response.Query)
	fmt.Printf("Terms: %v\n", response.Terms)
	fmt.Printf("Mode: %s\n", opts.Mode)
	fmt.Printf("Ranking: %s\n", opts.Rank)
	fmt.Printf("Strategy: %s\n", response.Plan.Strategy)
	fmt.Printf("Plan reason: %s\n", response.Plan.Reason)
	fmt.Printf("Index documents: %d\n", stats.Documents)
	fmt.Printf("Vocabulary: %d\n", stats.Vocabulary)
	fmt.Printf("Active terms: %d\n", features.ActiveTerms)
	fmt.Printf("Missing terms: %d\n", features.MissingTerms)
	fmt.Printf("Relevant postings: %d\n", features.TotalPostings)
	fmt.Printf("DF ratio: %.2f\n", features.DFRatio)

	fmt.Println("\n========== PERFORMANCE ==========")
	fmt.Printf("Index load: %s\n", initialization.LoadDuration)
	fmt.Printf("Initialization: %s\n", initialization.InitDuration)
	fmt.Printf("Query analysis: %s\n", response.Timings.Analysis)
	fmt.Printf("Query execution: %s\n", response.Timings.Retrieval)
	fmt.Printf("Result enrichment: %s\n", response.Timings.Enrichment)
	fmt.Printf("Warm search: %s\n", response.Timings.Total)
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
		fmt.Printf("\n%d. %s\n", i+1, result.Title)
		fmt.Printf("   Score: %.6f\n", result.Score)
		fmt.Printf("   Document ID: %d\n", result.DocID)

		if result.URL != "" {
			fmt.Printf("   URL: %s\n", result.URL)
		}
	}

	return nil
}
