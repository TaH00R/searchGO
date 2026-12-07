package robots

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"search-engine/internal/urlutil"

	"github.com/temoto/robotstxt"
)

type RobotsRules struct {
	group     *robotstxt.Group
	delay     time.Duration
	expiresAt time.Time
	err       error

	sitemaps []string
}

type originState struct {
	gate        chan struct{}
	rules       *RobotsRules
	lastRequest time.Time
}

type RobotsManager struct {
	client       *http.Client
	userAgent    string
	productToken string
	defaultDelay time.Duration

	mu      sync.Mutex
	origins map[string]*originState
}

func NewRobotsManager(
	userAgent string,
	productToken string,
	defaultDelay time.Duration,
) *RobotsManager {
	return &RobotsManager{
		client: &http.Client{
			Timeout: 10 * time.Second,

			CheckRedirect: func(
				req *http.Request,
				via []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},

		userAgent:    userAgent,
		productToken: productToken,
		defaultDelay: defaultDelay,

		origins: make(map[string]*originState),
	}
}

func (r *RobotsManager) getOriginState(
	origin string,
) *originState {
	r.mu.Lock()
	defer r.mu.Unlock()

	state, exists := r.origins[origin]

	if !exists {
		state = &originState{
			gate: make(chan struct{}, 1),
		}

		r.origins[origin] = state
	}

	return state
}

func (s *originState) lock(
	ctx context.Context,
) error {
	select {
	case s.gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			s.unlock()
			return err
		}

		return nil

	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *originState) unlock() {
	<-s.gate
}

func (s *originState) waitLocked(
	ctx context.Context,
	delay time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	remaining := time.Until(
		s.lastRequest.Add(delay),
	)

	if remaining > 0 {
		timer := time.NewTimer(remaining)
		defer timer.Stop()

		select {
		case <-timer.C:

		case <-ctx.Done():
			return ctx.Err()
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	s.lastRequest = time.Now()

	return nil
}

func (r *RobotsManager) fetchRulesLocked(
	ctx context.Context,
	origin string,
	state *originState,
) (*RobotsRules, error) {
	rules := &RobotsRules{
		delay: r.defaultDelay,
	}

	robotsURL := origin + "/robots.txt"

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		robotsURL,
		nil,
	)

	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", r.userAgent)

	if err := state.waitLocked(
		ctx,
		r.defaultDelay,
	); err != nil {
		return nil, err
	}

	resp, err := r.client.Do(req)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone:
		rules.expiresAt = time.Now().Add(
			24 * time.Hour,
		)

		return rules, nil

	case http.StatusOK:

	default:
		return nil, fmt.Errorf(
			"robots.txt returned status %d",
			resp.StatusCode,
		)
	}

	const maxRobotsBytes = 512 * 1024

	body, err := io.ReadAll(
		io.LimitReader(
			resp.Body,
			maxRobotsBytes+1,
		),
	)

	if err != nil {
		return nil, err
	}

	if len(body) > maxRobotsBytes {
		return nil, fmt.Errorf(
			"robots.txt too large",
		)
	}

	data, err := robotstxt.FromBytes(body)

	if err != nil {
		return nil, err
	}

	rules.sitemaps = extractSitemaps(body)

	rules.group = data.FindGroup(
		r.productToken,
	)

	if rules.group != nil &&
		rules.group.CrawlDelay > rules.delay {
		rules.delay = rules.group.CrawlDelay
	}

	rules.expiresAt = time.Now().Add(
		24 * time.Hour,
	)

	return rules, nil
}

func (r *RobotsManager) getRulesLocked(
	ctx context.Context,
	origin string,
	state *originState,
) (*RobotsRules, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if rules := state.rules; rules != nil {
		if time.Now().Before(rules.expiresAt) {
			return rules, rules.err
		}
	}

	rules, err := r.fetchRulesLocked(
		ctx,
		origin,
		state,
	)

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		state.rules = &RobotsRules{
			expiresAt: time.Now().Add(
				15 * time.Minute,
			),
			err: err,
		}

		return nil, err
	}

	state.rules = rules

	return rules, nil
}

func (r *RobotsManager) Allowed(
	targetURL string,
) (bool, error) {
	return r.AllowedContext(
		context.Background(),
		targetURL,
	)
}

func (r *RobotsManager) AllowedContext(
	ctx context.Context,
	targetURL string,
) (bool, error) {
	normalized, err := urlutil.NormalizeURL(targetURL)

	if err != nil {
		return false, err
	}

	u, err := url.Parse(normalized)

	if err != nil {
		return false, err
	}

	origin := u.Scheme + "://" + u.Host

	state := r.getOriginState(origin)

	if err := state.lock(ctx); err != nil {
		return false, err
	}

	defer state.unlock()

	rules, err := r.getRulesLocked(
		ctx,
		origin,
		state,
	)

	if err != nil {
		return false, err
	}

	if rules.group == nil {
		return true, nil
	}

	return rules.group.Test(u.RequestURI()), nil
}

func (r *RobotsManager) Wait(
	targetURL string,
) error {
	return r.WaitContext(
		context.Background(),
		targetURL,
	)
}

func (r *RobotsManager) WaitContext(
	ctx context.Context,
	targetURL string,
) error {
	normalized, err := urlutil.NormalizeURL(targetURL)

	if err != nil {
		return err
	}

	u, err := url.Parse(normalized)

	if err != nil {
		return err
	}

	origin := u.Scheme + "://" + u.Host

	state := r.getOriginState(origin)

	if err := state.lock(ctx); err != nil {
		return err
	}

	defer state.unlock()

	rules, err := r.getRulesLocked(
		ctx,
		origin,
		state,
	)

	if err != nil {
		return err
	}

	return state.waitLocked(ctx, rules.delay)
}

func (r *RobotsManager) CloseIdleConnections() {
	r.client.CloseIdleConnections()
}
