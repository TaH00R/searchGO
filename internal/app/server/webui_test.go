package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebUIAssets(t *testing.T) {
	s := createTestServer(t)

	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{
			"/",
			"text/html",
			"SearchGO",
		},
		{
			"/app.js",
			"javascript",
			"AbortController",
		},
		{
			"/style.css",
			"text/css",
			".suggestion",
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				tt.path,
				nil,
			)

			recorder := httptest.NewRecorder()

			s.Handler().ServeHTTP(recorder, req)

			if recorder.Code != http.StatusOK {
				t.Fatalf("unexpected status: %d", recorder.Code)
			}

			if !strings.Contains(
				recorder.Header().Get("Content-Type"),
				tt.contentType,
			) {
				t.Fatal("incorrect content type")
			}

			if !strings.Contains(
				recorder.Body.String(),
				tt.contains,
			) {
				t.Fatal("incorrect asset content")
			}
		})
	}
}

func TestWebUIUnknownRoute(t *testing.T) {
	s := createTestServer(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"/nonexistent-route",
		nil,
	)

	recorder := httptest.NewRecorder()

	s.Handler().ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestWebUIDoesNotInterceptAPI(t *testing.T) {
	s := createTestServer(t)

	for _, path := range []string{
		"/search?q=go",
		"/suggest?q=fa",
		"/health",
		"/stats",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				path,
				nil,
			)

			recorder := httptest.NewRecorder()

			s.Handler().ServeHTTP(recorder, req)

			if recorder.Code != http.StatusOK {
				t.Fatalf("unexpected status: %d", recorder.Code)
			}

			if !strings.Contains(
				recorder.Header().Get("Content-Type"),
				"application/json",
			) {
				t.Fatal("API did not return JSON")
			}
		})
	}
}
