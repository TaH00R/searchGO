package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"search-engine/internal/app/search"
)

type ReloadConfig struct {
	IndexPath    string
	Token        string
	EngineConfig search.EngineConfig
}

func (c ReloadConfig) Enabled() bool {
	return c.Token != ""
}

func (c ReloadConfig) Validate() error {
	if !c.Enabled() {
		return nil
	}

	if strings.TrimSpace(c.IndexPath) == "" {
		return fmt.Errorf("reload index path is required")
	}

	if len(c.Token) < 32 {
		return fmt.Errorf("reload token must contain at least 32 bytes")
	}

	if err := c.EngineConfig.BM25.Validate(); err != nil {
		return err
	}

	if err := c.EngineConfig.Planner.Validate(); err != nil {
		return err
	}

	return nil
}

type ReloadResponse struct {
	Status         string    `json:"status"`
	Generation     uint64    `json:"generation"`
	LoadedAt       time.Time `json:"loaded_at"`
	Documents      int       `json:"documents"`
	Vocabulary     int       `json:"vocabulary"`
	LoadDurationNS int64     `json:"load_duration_ns"`
	InitDurationNS int64     `json:"init_duration_ns"`
}

func validReloadToken(
	header string,
	expected string,
) bool {
	if expected == "" {
		return false
	}

	scheme, token, ok := strings.Cut(header, " ")

	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}

	actualHash := sha256.Sum256([]byte(token))
	expectedHash := sha256.Sum256([]byte(expected))

	return subtle.ConstantTimeCompare(
		actualHash[:],
		expectedHash[:],
	) == 1
}

func (s *Server) handleReload(
	w http.ResponseWriter,
	r *http.Request,
) {
	if !validReloadToken(
		r.Header.Get("Authorization"),
		s.reload.Token,
	) {
		w.Header().Set(
			"WWW-Authenticate",
			"Bearer",
		)

		writeError(
			w,
			http.StatusUnauthorized,
			"invalid administrator credentials",
		)

		return
	}

	if r.ContentLength != 0 ||
		len(r.TransferEncoding) != 0 ||
		r.URL.RawQuery != "" {
		writeError(
			w,
			http.StatusBadRequest,
			"reload accepts no body or query parameters",
		)

		return
	}

	if r.Context().Err() != nil {
		return
	}

	if !s.reloadMu.TryLock() {
		writeError(
			w,
			http.StatusConflict,
			"index reload already in progress",
		)

		return
	}

	defer s.reloadMu.Unlock()

	snapshot, initialization, err := s.snapshots.Reload(
		s.reload.IndexPath,
		s.reload.EngineConfig,
	)

	if err != nil {
		log.Printf("Index reload failed: %v", err)

		writeError(
			w,
			http.StatusInternalServerError,
			"index reload failed; previous snapshot retained",
		)

		return
	}

	stats := snapshot.Engine().Stats()

	w.Header().Set(
		"X-Index-Generation",
		strconv.FormatUint(snapshot.Generation(), 10),
	)

	writeJSON(w, http.StatusOK, ReloadResponse{
		Status:         "reloaded",
		Generation:     snapshot.Generation(),
		LoadedAt:       snapshot.LoadedAt(),
		Documents:      stats.Documents,
		Vocabulary:     stats.Vocabulary,
		LoadDurationNS: initialization.LoadDuration.Nanoseconds(),
		InitDurationNS: initialization.InitDuration.Nanoseconds(),
	})
}
