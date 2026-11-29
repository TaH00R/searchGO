package crawler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRobotsManager(t *testing.T) {
	requests := 0

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			req *http.Request,
		) {
			if req.URL.Path == "/robots.txt" {
				requests++

				w.Header().Set(
					"Content-Type",
					"text/plain",
				)

				fmt.Fprint(w, `
User-agent: *
Disallow: /private/
Allow: /private/public/
`)
				return
			}

			http.NotFound(w, req)
		}),
	)

	defer server.Close()

	manager := NewRobotsManager(
		"MySearchBot/0.1",
		"MySearchBot",
		time.Millisecond,
	)

	tests := []struct {
		path    string
		allowed bool
	}{
		{"/", true},
		{"/about", true},
		{"/private/data", false},
		{"/private/public/article", true},
	}

	for _, test := range tests {
		allowed, err := manager.Allowed(
			server.URL + test.path,
		)

		if err != nil {
			t.Fatal(err)
		}

		if allowed != test.allowed {
			t.Errorf(
				"%s: expected %v, got %v",
				test.path,
				test.allowed,
				allowed,
			)
		}
	}

	if requests != 1 {
		t.Errorf(
			"expected 1 robots request, got %d",
			requests,
		)
	}
}
