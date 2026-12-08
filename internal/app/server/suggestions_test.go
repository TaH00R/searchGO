package server

import (
	"net/http"
	"testing"
)

func TestSuggestionsHandler(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/suggest?q=ne&k=5",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	response := decodeResponse[SuggestionsResponse](
		t,
		recorder,
	)

	if response.Query != "ne" {
		t.Fatal("incorrect query")
	}

	if len(response.Suggestions) > 5 {
		t.Fatal("suggestion limit exceeded")
	}

	if response.Suggestions == nil {
		t.Fatal("expected JSON array")
	}

	if recorder.Header().Get("X-Index-Generation") == "" {
		t.Fatal("missing index generation")
	}
}

func TestSuggestionsInvalidLimit(t *testing.T) {
	s := createTestServer(t)

	for _, value := range []string{
		"0",
		"-1",
		"11",
		"invalid",
	} {
		t.Run(value, func(t *testing.T) {
			recorder := performRequest(
				s,
				http.MethodGet,
				"/suggest?q=new&k="+value,
			)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"unexpected status: %d",
					recorder.Code,
				)
			}
		})
	}
}

func TestSuggestionsEmptyQuery(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/suggest?q=",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	response := decodeResponse[SuggestionsResponse](
		t,
		recorder,
	)

	if len(response.Suggestions) != 0 {
		t.Fatal("expected no suggestions")
	}
}

func TestSuggestionsShortPrefix(t *testing.T) {
	s := createTestServer(t)

	recorder := performRequest(
		s,
		http.MethodGet,
		"/suggest?q=n",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	response := decodeResponse[SuggestionsResponse](
		t,
		recorder,
	)

	if len(response.Suggestions) != 0 {
		t.Fatal("expected no suggestions")
	}
}
