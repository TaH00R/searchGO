package dashboard

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	State                string  `json:"state"`
	Backend              string  `json:"backend"`
	Workers              int     `json:"workers"`
	Limit                int     `json:"limit"`
	Stored               int     `json:"stored"`
	Recovered            int     `json:"recovered"`
	Discovered           int     `json:"discovered"`
	Attempted            int     `json:"attempted"`
	Downloaded           int     `json:"downloaded"`
	Duplicates           int     `json:"duplicates"`
	Failed               int     `json:"failed"`
	Blocked              int     `json:"blocked"`
	EmptyPages           int     `json:"empty_pages"`
	Cancelled            int     `json:"cancelled"`
	Retried              int     `json:"retried"`
	Redirected           int     `json:"redirected"`
	RetryExhausted       int     `json:"retry_exhausted"`
	TrapRejected         int     `json:"trap_rejected"`
	OriginBudgetRejected int     `json:"origin_budget_rejected"`
	Bytes                int64   `json:"bytes"`
	SitemapsFetched      int     `json:"sitemaps_fetched"`
	SitemapsFailed       int     `json:"sitemaps_failed"`
	SitemapsBlocked      int     `json:"sitemaps_blocked"`
	SitemapsRetried      int     `json:"sitemaps_retried"`
	SitemapURLsAdded     int     `json:"sitemap_urls_added"`
	ElapsedSeconds       float64 `json:"elapsed_seconds"`
	PagesPerSecond       float64 `json:"pages_per_second"`
}

type Server struct {
	url       string
	http      *http.Server
	done      chan error
	closeOnce sync.Once
	closeErr  error
}

func Start(port int, snapshot func() Snapshot, control func(string) error) (*Server, error) {
	if port < 0 || port > 65535 || snapshot == nil || control == nil {
		return nil, fmt.Errorf("invalid dashboard configuration")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		listener.Close()
		return nil, err
	}
	host := listener.Addr().String()
	url := "http://" + host
	srv := &Server{url: url, done: make(chan error, 1)}
	srv.http = &http.Server{
		Handler:           newHandler(host, hex.EncodeToString(random[:]), snapshot, control),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		err := srv.http.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		srv.done <- err
		close(srv.done)
	}()
	return srv, nil
}

func (s *Server) URL() string { return s.url }

func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		err := s.http.Shutdown(ctx)
		if err != nil {
			err = errors.Join(err, s.http.Close())
		}
		s.closeErr = errors.Join(err, <-s.done)
	})
	return s.closeErr
}

func newHandler(host, token string, snapshot func() Snapshot, control func(string) error) http.Handler {
	origin := "http://" + host
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/", "/app.js", "/style.css", "/api/status":
			if r.Method != http.MethodGet {
				w.Header().Set("Allow", "GET")
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				io.WriteString(w, strings.ReplaceAll(pageHTML, "__CONTROL_TOKEN__", token))
			case "/app.js":
				w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
				io.WriteString(w, pageJS)
			case "/style.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				io.WriteString(w, pageCSS)
			case "/api/status":
				writeJSON(w, http.StatusOK, snapshot())
			}
		case "/api/control":
			if r.Method != http.MethodPost {
				w.Header().Set("Allow", "POST")
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Control-Token")), []byte(token)) != 1 {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid control token"})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			var request struct {
				Action string `json:"action"`
			}
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid control request"})
				return
			}
			switch request.Action {
			case "pause", "resume", "stop":
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown action"})
				return
			}
			if err := control(request.Action); err != nil {
				writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, snapshot())
		default:
			http.NotFound(w, r)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
