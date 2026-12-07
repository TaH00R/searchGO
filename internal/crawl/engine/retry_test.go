package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"search-engine/internal/crawl/fetcher"
)

func TestIsRetryableStatus(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{200, false},
		{400, false},
		{403, false},
		{404, false},
		{408, true},
		{429, true},
		{500, true},
		{501, false},
		{502, true},
		{503, true},
		{504, true},
	}

	for _, tt := range tests {
		got := IsRetryableStatus(tt.status)

		if got != tt.want {
			t.Errorf(
				"status %d: got %v, want %v",
				tt.status, got, tt.want,
			)
		}
	}
}

func TestBackoff(t *testing.T) {
	policy := DefaultRetryPolicy()

	expected := []time.Duration{
		time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
		30 * time.Second,
		30 * time.Second,
	}

	for i, want := range expected {
		got := policy.Backoff(i)

		if got != want {
			t.Errorf(
				"retry %d: got %v, want %v",
				i, got, want,
			)
		}
	}
}

func TestRetryJitter(t *testing.T) {
	policy := DefaultRetryPolicy()

	for retry := 0; retry < 10; retry++ {
		limit := policy.Backoff(retry)

		for i := 0; i < 1000; i++ {
			delay := policy.Delay(retry)

			if delay < 0 || delay >= limit {
				t.Fatalf(
					"delay %v outside bounds [0, %v)",
					delay, limit,
				)
			}
		}
	}
}

func TestParseRetryAfter(t *testing.T) {

	now := time.Date(
		2026, 12, 1, 12, 0, 0, 0,
		time.UTC,
	)

	tests := []struct {
		name  string
		value string
		want  time.Duration
		valid bool
	}{
		{"Seconds", "120", 120 * time.Second, true},
		{"Zero", "0", 0, true},
		{"Negative", "-5", 0, false},
		{"Invalid", "abc", 0, false},
		{"Empty", "", 0, false},
		{"Overflow", "9223372036854775807", 0, false},
		{
			"FutureDate",
			now.Add(time.Minute).Format(http.TimeFormat),
			time.Minute,
			true,
		},
		{
			"PastDate",
			now.Add(-time.Minute).Format(http.TimeFormat),
			0,
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			got, valid := ParseRetryAfter(tt.value, now)

			if got != tt.want || valid != tt.valid {
				t.Errorf(
					"got (%v, %v), want (%v, %v)",
					got, valid, tt.want, tt.valid,
				)
			}
		})
	}
}

func TestRetryDelay(t *testing.T) {

	policy := DefaultRetryPolicy()
	now := time.Now()

	delay := policy.RetryDelay(0, "120", now)

	if delay != 120*time.Second {
		t.Fatalf("unexpected delay: %v", delay)
	}

	delay = policy.RetryDelay(0, "invalid", now)

	if delay < 0 || delay >= policy.BaseDelay {
		t.Fatalf("invalid fallback delay: %v", delay)
	}
}

func TestIsRetryableError(t *testing.T) {

	ctx := context.Background()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"Nil", nil, false},
		{"Cancelled", context.Canceled, false},
		{"Timeout", context.DeadlineExceeded, true},
		{"Reset", syscall.ECONNRESET, true},
		{"Refused", syscall.ECONNREFUSED, true},
		{"UnexpectedEOF", io.ErrUnexpectedEOF, true},
		{
			"WrappedReset",
			fmt.Errorf("fetch: %w", syscall.ECONNRESET),
			true,
		},
		{
			"TemporaryDNS",
			&net.DNSError{IsTemporary: true},
			true,
		},
		{
			"MissingHost",
			&net.DNSError{IsNotFound: true},
			false,
		},
		{
			"UnknownError",
			errors.New("invalid response"),
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			got := IsRetryableError(ctx, tt.err)

			if got != tt.want {
				t.Errorf(
					"got %v, want %v",
					got, tt.want,
				)
			}
		})
	}
}

func TestRetryCancelledContext(t *testing.T) {

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	if IsRetryableError(ctx, syscall.ECONNRESET) {
		t.Fatal("retried after crawl cancellation")
	}
}

func TestRetryBudget(t *testing.T) {

	policy := DefaultRetryPolicy()

	for i := 0; i < policy.MaxRetries; i++ {

		if !policy.CanRetry(i) {
			t.Fatalf("retry %d rejected", i)
		}
	}

	if policy.CanRetry(policy.MaxRetries) {
		t.Fatal("retry budget exceeded")
	}

	if policy.CanRetry(-1) {
		t.Fatal("negative retry count accepted")
	}
}

func TestRetryPolicyValidation(t *testing.T) {

	policy := DefaultRetryPolicy()

	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}

	invalid := []RetryPolicy{
		{-1, time.Second, time.Minute},
		{3, 0, time.Minute},
		{3, time.Minute, time.Second},
	}

	for _, p := range invalid {

		if p.Validate() == nil {
			t.Errorf("accepted invalid policy: %+v", p)
		}
	}
}

func TestRetryDecision(t *testing.T) {

	policy := DefaultRetryPolicy()
	ctx := context.Background()
	now := time.Now()

	tests := []struct {
		name    string
		err     error
		retries int
		want    bool
	}{
		{
			"NotFound",
			&fetcher.HTTPStatusError{StatusCode: 404},
			0,
			false,
		},
		{
			"RateLimited",
			&fetcher.HTTPStatusError{
				StatusCode: 429,
				RetryAfter: "120",
			},
			0,
			true,
		},
		{
			"Unavailable",
			&fetcher.HTTPStatusError{StatusCode: 503},
			0,
			true,
		},
		{
			"NetworkReset",
			syscall.ECONNRESET,
			0,
			true,
		},
		{
			"Exhausted",
			&fetcher.HTTPStatusError{StatusCode: 503},
			3,
			false,
		},
		{
			"Cancelled",
			context.Canceled,
			0,
			false,
		},
		{
			"NoError",
			nil,
			0,
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			decision := policy.Decide(
				ctx,
				tt.err,
				tt.retries,
				now,
			)

			if decision.ShouldRetry != tt.want {
				t.Errorf(
					"got %v, want %v",
					decision.ShouldRetry,
					tt.want,
				)
			}
		})
	}
}

func TestRetryDecisionServerDelay(t *testing.T) {

	policy := DefaultRetryPolicy()

	decision := policy.Decide(
		context.Background(),
		&fetcher.HTTPStatusError{
			StatusCode: 429,
			RetryAfter: "120",
		},
		0,
		time.Now(),
	)

	if !decision.ShouldRetry {
		t.Fatal("expected retry")
	}

	if decision.Delay != 120*time.Second {
		t.Fatalf(
			"unexpected delay: %v",
			decision.Delay,
		)
	}
}
