package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"search-engine/internal/app/search"
	"search-engine/internal/retrieval"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

type StatusResponse struct {
	Status string `json:"status"`
}

type StatsResponse struct {
	search.EngineStats
	Generation uint64    `json:"generation"`
	LoadedAt   time.Time `json:"loaded_at"`
}

func writeJSON(
	w http.ResponseWriter,
	status int,
	value any,
) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(
			w,
			"failed to encode response",
			http.StatusInternalServerError,
		)

		return
	}

	w.Header().Set(
		"Content-Type",
		"application/json; charset=utf-8",
	)

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	w.WriteHeader(status)

	_, _ = w.Write(data)
}

func writeError(
	w http.ResponseWriter,
	status int,
	message string,
) {
	writeJSON(w, status, ErrorResponse{
		Error: message,
	})
}

func (s *Server) handleHealth(
	w http.ResponseWriter,
	r *http.Request,
) {
	writeJSON(w, http.StatusOK, StatusResponse{
		Status: "ok",
	})
}

func (s *Server) handleReady(
	w http.ResponseWriter,
	r *http.Request,
) {
	snapshot := s.snapshots.Current()

	if snapshot == nil {
		writeJSON(
			w,
			http.StatusServiceUnavailable,
			StatusResponse{
				Status: "not_ready",
			},
		)

		return
	}

	writeJSON(w, http.StatusOK, StatusResponse{
		Status: "ready",
	})
}

func (s *Server) handleStats(
	w http.ResponseWriter,
	r *http.Request,
) {
	snapshot := s.snapshots.Current()

	if snapshot == nil {
		writeError(
			w,
			http.StatusServiceUnavailable,
			"search engine unavailable",
		)

		return
	}

	w.Header().Set(
		"X-Index-Generation",
		strconv.FormatUint(snapshot.Generation(), 10),
	)

	writeJSON(w, http.StatusOK, StatsResponse{
		EngineStats: snapshot.Engine().Stats(),
		Generation:  snapshot.Generation(),
		LoadedAt:    snapshot.LoadedAt(),
	})
}

func parseSearchOptions(
	params url.Values,
	maxResults int,
) (retrieval.AdaptiveSearchOptions, error) {
	opts := retrieval.DefaultAdaptiveSearchOptions()

	opts.Limit = min(opts.Limit, maxResults)

	if params.Has("mode") {
		opts.Mode = params.Get("mode")
	}

	if params.Has("rank") {
		opts.Rank = params.Get("rank")
	}

	if params.Has("strategy") {
		opts.Strategy = retrieval.RetrievalStrategy(
			params.Get("strategy"),
		)
	}

	if params.Has("k") {
		limit, err := strconv.Atoi(params.Get("k"))

		if err != nil {
			return opts, fmt.Errorf(
				"invalid result limit",
			)
		}

		opts.Limit = limit
	}

	if params.Has("exact_count") {
		exact, err := strconv.ParseBool(
			params.Get("exact_count"),
		)

		if err != nil {
			return opts, fmt.Errorf(
				"invalid exact_count value",
			)
		}

		opts.RequireExactCount = exact
	}

	if opts.Limit > maxResults {
		return opts, fmt.Errorf(
			"result limit exceeds maximum of %d",
			maxResults,
		)
	}

	if err := opts.SearchOptions.Validate(); err != nil {
		return opts, err
	}

	switch opts.Strategy {
	case retrieval.StrategyAuto,
		retrieval.StrategyReference,
		retrieval.StrategyDAAT,
		retrieval.StrategyMaxScore,
		retrieval.StrategyWAND,
		retrieval.StrategyBlockMax:
	default:
		return opts, fmt.Errorf(
			"invalid retrieval strategy",
		)
	}

	if opts.Strategy == retrieval.StrategyMaxScore ||
		opts.Strategy == retrieval.StrategyWAND ||
		opts.Strategy == retrieval.StrategyBlockMax {

		if opts.Rank != "bm25" {
			return opts, fmt.Errorf(
				"pruning strategy requires BM25 ranking",
			)
		}

		if opts.Mode != "or" {
			return opts, fmt.Errorf(
				"pruning strategy requires OR mode",
			)
		}

		if opts.RequireExactCount {
			return opts, fmt.Errorf(
				"pruning strategy requires non-exact counting",
			)
		}
	}

	return opts, nil
}

func writeSearchContextError(
	w http.ResponseWriter,
	parent context.Context,
	err error,
) bool {
	if parent.Err() != nil {
		return true
	}

	if errors.Is(err, context.DeadlineExceeded) {
		writeError(
			w,
			http.StatusGatewayTimeout,
			"query execution deadline exceeded",
		)

		return true
	}

	if errors.Is(err, context.Canceled) {
		writeError(
			w,
			http.StatusServiceUnavailable,
			"query execution cancelled",
		)

		return true
	}

	return false
}

func (s *Server) handleSearch(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Context().Err() != nil {
		return
	}

	snapshot := s.snapshots.Current()

	if snapshot == nil {
		writeError(
			w,
			http.StatusServiceUnavailable,
			"search engine unavailable",
		)

		return
	}

	params, err := url.ParseQuery(r.URL.RawQuery)

	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"invalid query parameters",
		)

		return
	}

	query := params.Get("q")

	if len(query) > s.config.MaxQueryBytes {
		writeError(
			w,
			http.StatusBadRequest,
			"query exceeds maximum size",
		)

		return
	}

	query = strings.TrimSpace(query)

	if query == "" {
		writeError(
			w,
			http.StatusBadRequest,
			"query is required",
		)

		return
	}

	language := params.Get("lang")

	if language == "" {
		language = "en"
	}

	opts, err := parseSearchOptions(
		params,
		s.config.MaxResults,
	)

	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(),
		s.config.QueryTimeout,
	)

	defer cancel()

	response, err := snapshot.Engine().SearchContext(
		ctx,
		query,
		language,
		opts,
	)

	if r.Context().Err() != nil {
		return
	}

	if contextErr := ctx.Err(); contextErr != nil {
		err = contextErr
	}

	if err != nil {
		if writeSearchContextError(
			w,
			r.Context(),
			err,
		) {
			return
		}

		if strings.HasPrefix(
			err.Error(),
			"missing document metadata:",
		) {
			writeError(
				w,
				http.StatusInternalServerError,
				"internal search error",
			)

			return
		}

		writeError(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

		return
	}

	w.Header().Set(
		"X-Index-Generation",
		strconv.FormatUint(snapshot.Generation(), 10),
	)

	writeJSON(w, http.StatusOK, response)
}
