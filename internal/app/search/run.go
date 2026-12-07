package search

import (
	"fmt"
	"time"

	"search-engine/internal/document"
	"search-engine/internal/persistence"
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
		Mode: search.Mode, Rank: search.Rank, Strategy: string(search.Strategy),
		Limit: search.Limit, BlockSize: planner.BlockSize,
		K1: bm25.K1, B: bm25.B, RequireExactCount: search.RequireExactCount,
	}
}

func Run(path, query, language string, options Options) error {
	opts := retrieval.AdaptiveSearchOptions{
		SearchOptions:     retrieval.SearchOptions{Mode: options.Mode, Rank: options.Rank, Limit: options.Limit},
		Strategy:          retrieval.RetrievalStrategy(options.Strategy),
		RequireExactCount: options.RequireExactCount,
	}
	cfg := retrieval.BM25Config{K1: options.K1, B: options.B}
	plannerCfg := retrieval.DefaultPlannerConfig()
	plannerCfg.BlockSize = options.BlockSize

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

	idx, analyzerConfig, err := persistence.LoadFile(path)
	if err != nil {
		return err
	}

	loadDuration := time.Since(loadStart)

	initStart := time.Now()

	processor := document.NewProcessor(analyzerConfig)

	ranker, err := retrieval.NewBM25Ranker(idx, cfg)
	if err != nil {
		return err
	}

	adaptive, err := retrieval.NewAdaptiveRanker(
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
