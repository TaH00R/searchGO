package engine

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"search-engine/internal/crawl/fetcher"
)

type RetryPolicy struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}

type RetryDecision struct {
	ShouldRetry bool
	Delay       time.Duration
}

func (p RetryPolicy) Decide(
	ctx context.Context,
	err error,
	retriesUsed int,
	now time.Time,
) RetryDecision {

	if err == nil ||
		ctx.Err() != nil ||
		!p.CanRetry(retriesUsed) {

		return RetryDecision{}
	}

	var statusErr *fetcher.HTTPStatusError

	if errors.As(err, &statusErr) {

		if !IsRetryableStatus(statusErr.StatusCode) {
			return RetryDecision{}
		}

		return RetryDecision{
			ShouldRetry: true,
			Delay: p.RetryDelay(
				retriesUsed,
				statusErr.RetryAfter,
				now,
			),
		}
	}

	if IsRetryableError(ctx, err) {
		return RetryDecision{
			ShouldRetry: true,
			Delay:       p.Delay(retriesUsed),
		}
	}

	return RetryDecision{}
}

func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		MaxDelay:   30 * time.Second,
	}
}

func IsRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:

		return true

	default:
		return false
	}
}

func (p RetryPolicy) Backoff(retry int) time.Duration {
	if retry < 0 {
		retry = 0
	}

	delay := p.BaseDelay

	for i := 0; i < retry; i++ {
		if delay > p.MaxDelay/2 {
			return p.MaxDelay
		}

		delay *= 2
	}

	return min(delay, p.MaxDelay)
}

func (p RetryPolicy) Delay(retry int) time.Duration {
	delay := p.Backoff(retry)

	if delay <= 0 {
		return 0
	}

	return time.Duration(
		rand.Int63n(int64(delay)),
	)
}

func ParseRetryAfter(
	value string,
	now time.Time,
) (time.Duration, bool) {

	value = strings.TrimSpace(value)

	if value == "" {
		return 0, false
	}

	seconds, err := strconv.ParseUint(value, 10, 64)

	if err == nil {
		const maxSeconds = uint64(
			(1<<63 - 1) / int64(time.Second),
		)

		if seconds > maxSeconds {
			return 0, false
		}

		return time.Duration(seconds) * time.Second, true
	}

	date, err := http.ParseTime(value)

	if err != nil {
		return 0, false
	}

	return max(0, date.Sub(now)), true
}

func (p RetryPolicy) RetryDelay(
	retry int,
	retryAfter string,
	now time.Time,
) time.Duration {

	delay := p.Delay(retry)

	serverDelay, valid := ParseRetryAfter(
		retryAfter,
		now,
	)

	if valid && serverDelay > delay {
		return serverDelay
	}

	return delay
}

func IsRetryableError(
	ctx context.Context,
	err error,
) bool {

	if err == nil || ctx.Err() != nil {
		return false
	}

	if errors.Is(err, context.Canceled) {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var dnsErr *net.DNSError

	if errors.As(err, &dnsErr) {
		return !dnsErr.IsNotFound &&
			(dnsErr.IsTimeout || dnsErr.IsTemporary)
	}

	var netErr net.Error

	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	if errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE) {

		return true
	}

	return errors.Is(err, io.ErrUnexpectedEOF)
}

func (p RetryPolicy) CanRetry(
	retriesUsed int,
) bool {

	return retriesUsed >= 0 &&
		retriesUsed < p.MaxRetries
}

func (p RetryPolicy) Validate() error {

	if p.MaxRetries < 0 {
		return errors.New(
			"max retries cannot be negative",
		)
	}

	if p.BaseDelay <= 0 {
		return errors.New(
			"base delay must be positive",
		)
	}

	if p.MaxDelay < p.BaseDelay {
		return errors.New(
			"max delay cannot be less than base delay",
		)
	}

	return nil
}
