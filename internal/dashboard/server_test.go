package dashboard

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDashboardHandler(t *testing.T) {
	const host = "127.0.0.1:8080"
	const token = "test-secret"
	state := "running"
	calls := 0
	h := newHandler(host, token, func() Snapshot {
		return Snapshot{State: state, Backend: "sqlite", Limit: 100, Stored: 12, Recovered: 8}
	}, func(action string) error {
		calls++
		if action == "pause" && state == "running" {
			state = "pausing"
			return nil
		}
		return errors.New("invalid transition")
	})
	request := func(method, path, origin, auth, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if auth != "" {
			r.Header.Set("X-Control-Token", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/", "/app.js", "/style.css"} {
		w := request(http.MethodGet, path, "", "", "")
		if w.Code != http.StatusOK || w.Body.Len() == 0 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("asset %s: %d", path, w.Code)
		}
		if path == "/" && (!strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), "__CONTROL_TOKEN__")) {
			t.Fatal("missing control token")
		}
	}
	w := request(http.MethodGet, "/api/status", "", "", "")
	var status Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || status.Stored != 12 || status.Recovered != 8 || status.State != "running" {
		t.Fatalf("bad snapshot: %+v %v", status, err)
	}
	cases := []struct {
		method, path, origin, token, body string
		status                            int
	}{
		{"GET", "/api/control", "", "", "", 405},
		{"POST", "/api/control", "", "", `{"action":"pause"}`, 403},
		{"POST", "/api/control", "https://foreign.example", token, `{"action":"pause"}`, 403},
		{"POST", "/api/control", "", token, `{"action":"invalid"}`, 400},
		{"POST", "/api/control", "", token, `{"action":"pause"} {}`, 400},
		{"POST", "/api/control", "", token, `{"action":"pause","extra":1}`, 400},
		{"POST", "/api/control", "", token, `{"action":"` + strings.Repeat("a", 2048) + `"}`, 400},
		{"POST", "/api/status", "", token, "", 405},
		{"GET", "/unknown", "", "", "", 404},
	}
	for _, tc := range cases {
		w := request(tc.method, tc.path, tc.origin, tc.token, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s %s: got %d want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
	if calls != 0 {
		t.Fatal("rejected request invoked controller")
	}
	w = request("POST", "/api/control", "http://"+host, token, `{"action":"pause"}`)
	if w.Code != 200 || state != "pausing" {
		t.Fatalf("pause failed: %s", w.Body.String())
	}
	w = request("POST", "/api/control", "", token, `{"action":"pause"}`)
	if w.Code != 409 {
		t.Fatal("invalid transition not reported")
	}
	r := httptest.NewRequest("GET", "http://foreign.example/api/status", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("unexpected Host accepted")
	}
}

func TestDashboardServerLoopback(t *testing.T) {
	var mu sync.Mutex
	state := "running"
	srv, err := Start(0, func() Snapshot { mu.Lock(); defer mu.Unlock(); return Snapshot{State: state} }, func(action string) error { mu.Lock(); defer mu.Unlock(); state = action; return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if !strings.HasPrefix(srv.URL(), "http://127.0.0.1:") {
		t.Fatal(srv.URL())
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	r, err := client.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil || r.StatusCode != 200 || !strings.Contains(string(body), `"state":"running"`) {
		t.Fatalf("unexpected response %s %v", body, err)
	}
	if err := srv.Close(); err != nil {
		t.Fatal(err)
	}
	r, err = client.Get(srv.URL() + "/api/status")
	if err == nil {
		r.Body.Close()
		t.Fatal("server remained reachable")
	}
}
