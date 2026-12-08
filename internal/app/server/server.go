package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"search-engine/internal/app/search"
	"search-engine/internal/webui"
)

type Server struct {
	snapshots *search.SnapshotManager
	config    Config
	reload    ReloadConfig
	reloadMu  sync.Mutex
	admission *AdmissionController
	http      *http.Server
}

func New(
	engine *search.Engine,
	config Config,
) (*Server, error) {
	return NewWithReload(
		engine,
		config,
		ReloadConfig{},
	)
}

func NewWithReload(
	engine *search.Engine,
	config Config,
	reload ReloadConfig,
) (*Server, error) {
	if engine == nil {
		return nil, fmt.Errorf("nil search engine")
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	if err := reload.Validate(); err != nil {
		return nil, err
	}

	manager, err := search.NewSnapshotManager(engine)
	if err != nil {
		return nil, err
	}

	s := &Server{
		snapshots: manager,
		config:    config,
		reload:    reload,
		admission: newAdmissionController(
			config.MaxConcurrentSearches,
		),
	}

	mux := http.NewServeMux()

	ui, err := webui.NewHandler()
	if err != nil {
		return nil, fmt.Errorf("initialize web UI: %w", err)
	}

	mux.Handle("GET /{$}", ui)
	mux.Handle("GET /index.html", ui)
	mux.Handle("GET /style.css", ui)
	mux.Handle("GET /app.js", ui)

	mux.HandleFunc("GET /search", s.admission.wrap(s.handleSearch))
	mux.HandleFunc("GET /suggest", s.admission.wrap(s.handleSuggestions))

	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /ready", s.handleReady)
	mux.HandleFunc("GET /stats", s.handleStats)
	mux.HandleFunc("GET /metrics", s.handleMetrics)

	if reload.Enabled() {
		mux.HandleFunc("POST /admin/reload", s.handleReload)
	}

	s.http = &http.Server{
		Addr:              config.Address,
		Handler:           mux,
		ReadHeaderTimeout: config.ReadHeaderTimeout,
		ReadTimeout:       config.ReadTimeout,
		WriteTimeout:      config.WriteTimeout,
		IdleTimeout:       config.IdleTimeout,
		MaxHeaderBytes:    config.MaxHeaderBytes,
	}

	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.http.Handler
}

func (s *Server) ListenAndServe() error {
	err := s.http.ListenAndServe()

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) Close() error {
	return s.http.Close()
}

func (s *Server) Run(ctx context.Context) error {
	done := make(chan error, 1)

	go func() {
		done <- s.ListenAndServe()
	}()

	select {
	case err := <-done:
		return err

	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			s.config.ShutdownTimeout,
		)

		defer cancel()

		if err := s.Shutdown(shutdownCtx); err != nil {
			_ = s.Close()
			<-done
			return err
		}

		return <-done
	}
}
