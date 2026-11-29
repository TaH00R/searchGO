/*
robots are.txt rules manager for the crawler package.
It provides functionality to fetch, cache, and check robots.txt rules for different origins.
The RobotsManager struct manages the fetching and caching of robots.txt rules,
while the RobotsRules struct holds the parsed rules and associated metadata.
*/

package crawler

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/temoto/robotstxt"
)

type RobotsRules struct {
	group     *robotstxt.Group
	delay     time.Duration
	expiresAt time.Time
	err       error
}

type RobotsManager struct {
	client       *http.Client
	userAgent    string
	productToken string
	defaultDelay time.Duration
	cache        map[string]*RobotsRules
	lastRequest  map[string]time.Time
}

// create a new RobotsManager with the specified user agent, product token, and default delay between requests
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

		cache: make(map[string]*RobotsRules),

		lastRequest: make(map[string]time.Time),
	}
}

// wait for the specified delay before making a request to the given origin
func (r *RobotsManager) wait(
	origin string,
	delay time.Duration,
) {
	last, exists := r.lastRequest[origin]

	if exists {
		elapsed := time.Since(last)

		if elapsed < delay {
			time.Sleep(delay - elapsed)
		}
	}

	r.lastRequest[origin] = time.Now()
}

// fetch the robots.txt rules for the given origin and return a RobotsRules struct
func (r *RobotsManager) fetchRules(
	origin string,
) (*RobotsRules, error) {

	rules := &RobotsRules{
		delay:     r.defaultDelay,
		expiresAt: time.Now().Add(24 * time.Hour),
	}

	robotsURL := origin + "/robots.txt"

	req, err := http.NewRequest(
		http.MethodGet,
		robotsURL,
		nil,
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", r.userAgent)

	r.wait(origin, r.defaultDelay)

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone:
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
		io.LimitReader(resp.Body, maxRobotsBytes+1),
	)
	if err != nil {
		return nil, err
	}

	if len(body) > maxRobotsBytes {
		return nil, fmt.Errorf("robots.txt too large")
	}

	data, err := robotstxt.FromBytes(body)
	if err != nil {
		return nil, err
	}

	rules.group = data.FindGroup(r.productToken)

	if rules.group != nil &&
		rules.group.CrawlDelay > rules.delay {

		rules.delay = rules.group.CrawlDelay
	}

	return rules, nil
}

// get the robots.txt rules for the given origin, either from the cache or by fetching them if not present or expired
func (r *RobotsManager) getRules(
	origin string,
) (*RobotsRules, error) {

	if rules, exists := r.cache[origin]; exists {
		if time.Now().Before(rules.expiresAt) {
			return rules, rules.err
		}
	}

	rules, err := r.fetchRules(origin)
	if err != nil {
		r.cache[origin] = &RobotsRules{expiresAt: time.Now().Add(15 * time.Minute), err: err}
		return nil, err
	}

	r.cache[origin] = rules

	return rules, nil
}

// check if the given URL is allowed to be crawled according to the robots.txt rules for its origin
func (r *RobotsManager) Allowed(
	targetURL string,
) (bool, error) {

	normalized, err := NormalizeURL(targetURL)
	if err != nil {
		return false, err
	}

	u, err := url.Parse(normalized)
	if err != nil {
		return false, err
	}

	origin := u.Scheme + "://" + u.Host

	rules, err := r.getRules(origin)
	if err != nil {
		return false, err
	}

	if rules.group == nil {
		return true, nil
	}

	return rules.group.Test(u.RequestURI()), nil
}

// wait for the specified delay before making a request to the given origin
func (r *RobotsManager) Wait(
	targetURL string,
) error {

	normalized, err := NormalizeURL(targetURL)
	if err != nil {
		return err
	}

	u, err := url.Parse(normalized)
	if err != nil {
		return err
	}

	origin := u.Scheme + "://" + u.Host

	rules, err := r.getRules(origin)
	if err != nil {
		return err
	}

	r.wait(origin, rules.delay)

	return nil
}
