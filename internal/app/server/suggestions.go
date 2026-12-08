package server

import (
	"net/http"
	"strconv"
	"unicode/utf8"

	"search-engine/internal/app/search"
)

type SuggestionsResponse struct {
	Query       string              `json:"query"`
	Suggestions []search.Suggestion `json:"suggestions"`
}

func (s *Server) handleSuggestions(
	w http.ResponseWriter,
	r *http.Request,
) {
	params := r.URL.Query()

	query := params.Get("q")

	if !utf8.ValidString(query) ||
		utf8.RuneCountInString(query) > 256 {
		writeError(
			w,
			http.StatusBadRequest,
			"invalid suggestion query",
		)

		return
	}

	limit := 5

	if params.Has("k") {
		value, err := strconv.Atoi(params.Get("k"))

		if err != nil ||
			value < 1 ||
			value > search.MaxSuggestions {
			writeError(
				w,
				http.StatusBadRequest,
				"invalid suggestion limit",
			)

			return
		}

		limit = value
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

	suggestions := snapshot.Engine().Suggest(
		query,
		limit,
	)

	w.Header().Set(
		"X-Index-Generation",
		strconv.FormatUint(snapshot.Generation(), 10),
	)

	writeJSON(w, http.StatusOK, SuggestionsResponse{
		Query:       query,
		Suggestions: suggestions,
	})
}
