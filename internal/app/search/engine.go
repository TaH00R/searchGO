package search

import (
	"context"
	"fmt"
	"time"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
	"search-engine/internal/query"
	"search-engine/internal/retrieval"
)

type EngineConfig struct {
	BM25    retrieval.BM25Config
	Planner retrieval.PlannerConfig
}

func DefaultEngineConfig() EngineConfig {
	return EngineConfig{
		BM25:    retrieval.DefaultBM25Config(),
		Planner: retrieval.DefaultPlannerConfig(),
	}
}

type Engine struct {
	index      *index.InvertedIndex
	processor  *document.Processor
	ranker     *retrieval.AdaptiveRanker
	vocabulary *query.Vocabulary
}

type InitializationStats struct {
	LoadDuration time.Duration
	InitDuration time.Duration
}

type EngineStats struct {
	Documents  int `json:"documents"`
	Vocabulary int `json:"vocabulary"`
}

type SearchHit struct {
	DocID uint32  `json:"doc_id"`
	Title string  `json:"title"`
	URL   string  `json:"url,omitempty"`
	Score float64 `json:"score"`
}

type SearchTimings struct {
	Analysis   time.Duration `json:"analysis_ns"`
	Retrieval  time.Duration `json:"retrieval_ns"`
	Enrichment time.Duration `json:"enrichment_ns"`
	Total      time.Duration `json:"total_ns"`
}

type SearchResponse struct {
	Query             string              `json:"query"`
	Terms             []string            `json:"terms"`
	Expanded          bool                `json:"expanded"`
	QueryGroups       [][]string          `json:"query_groups,omitempty"`
	Results           []SearchHit         `json:"results"`
	TotalMatches      int                 `json:"total_matches"`
	TotalMatchesExact bool                `json:"total_matches_exact"`
	DocumentsScored   int                 `json:"documents_scored"`
	Plan              retrieval.QueryPlan `json:"plan"`
	Timings           SearchTimings       `json:"timings"`
}

func LoadEngine(
	path string,
	config EngineConfig,
) (*Engine, InitializationStats, error) {
	var stats InitializationStats

	if err := config.BM25.Validate(); err != nil {
		return nil, stats, err
	}

	if err := config.Planner.Validate(); err != nil {
		return nil, stats, err
	}

	loadStart := time.Now()

	idx, analyzerConfig, err := persistence.LoadFile(path)
	if err != nil {
		return nil, stats, fmt.Errorf("load index: %w", err)
	}

	stats.LoadDuration = time.Since(loadStart)

	initStart := time.Now()

	processor := document.NewProcessor(analyzerConfig)

	ranker, err := retrieval.NewBM25Ranker(
		idx,
		config.BM25,
	)
	if err != nil {
		return nil, stats, fmt.Errorf(
			"initialize BM25: %w",
			err,
		)
	}

	adaptive, err := retrieval.NewAdaptiveRanker(
		ranker,
		config.Planner,
	)
	if err != nil {
		return nil, stats, fmt.Errorf(
			"initialize adaptive ranker: %w",
			err,
		)
	}

	vocabulary := query.NewVocabulary(idx)

	stats.InitDuration = time.Since(initStart)

	engine := &Engine{
		index:      idx,
		processor:  processor,
		ranker:     adaptive,
		vocabulary: vocabulary,
	}

	return engine, stats, nil
}

func (e *Engine) Stats() EngineStats {
	return EngineStats{
		Documents:  e.index.DocumentCount(),
		Vocabulary: e.index.VocabularySize(),
	}
}

func (e *Engine) Search(
	query string,
	language string,
	opts retrieval.AdaptiveSearchOptions,
) (SearchResponse, error) {
	return e.SearchContext(
		context.Background(),
		query,
		language,
		opts,
	)
}

func (e *Engine) SearchContext(
	ctx context.Context,
	query string,
	language string,
	opts retrieval.AdaptiveSearchOptions,
) (SearchResponse, error) {
	totalStart := time.Now()

	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}

	if err := opts.SearchOptions.Validate(); err != nil {
		return SearchResponse{}, err
	}

	analysisStart := time.Now()

	terms := e.processor.AnalyzeQuery(query, language)

	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}

	if len(terms) == 0 {
		return SearchResponse{}, fmt.Errorf(
			"query contains no searchable terms",
		)
	}

	expansion := e.vocabulary.Expand(terms)

	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}

	analysisDuration := time.Since(analysisStart)

	retrievalStart := time.Now()

	var response retrieval.AdaptiveSearchResponse
	var err error

	if expansion.Expanded {
		response, err = e.ranker.ExecuteGroupedContext(
			ctx,
			expansion.Groups,
			opts,
		)
	} else {
		response, err = e.ranker.ExecuteContext(
			ctx,
			terms,
			opts,
		)
	}

	if err != nil {
		return SearchResponse{}, err
	}

	retrievalDuration := time.Since(retrievalStart)

	enrichmentStart := time.Now()

	hits := make([]SearchHit, 0, len(response.Results))

	for i, result := range response.Results {
		if i&63 == 0 {
			if err := ctx.Err(); err != nil {
				return SearchResponse{}, err
			}
		}

		doc, ok := e.index.Document(result.DocID)
		if !ok {
			return SearchResponse{}, fmt.Errorf(
				"missing document metadata: %d",
				result.DocID,
			)
		}

		hits = append(hits, SearchHit{
			DocID: result.DocID,
			Title: doc.Title,
			URL:   doc.URL,
			Score: result.Score,
		})
	}

	enrichmentDuration := time.Since(enrichmentStart)

	if err := ctx.Err(); err != nil {
		return SearchResponse{}, err
	}

	return SearchResponse{
		Query:             query,
		Terms:             terms,
		Expanded:          expansion.Expanded,
		QueryGroups:       expansion.Groups,
		Results:           hits,
		TotalMatches:      response.TotalMatches,
		TotalMatchesExact: response.TotalMatchesExact,
		DocumentsScored:   response.DocumentsScored,
		Plan:              response.Plan,
		Timings: SearchTimings{
			Analysis:   analysisDuration,
			Retrieval:  retrievalDuration,
			Enrichment: enrichmentDuration,
			Total:      time.Since(totalStart),
		},
	}, nil
}
