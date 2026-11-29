/*
this file contains functions for
resolving and normalizing URLs, as well as processing a list of links to extract unique, valid URLs.
The ResolveURL function takes a base URL and a raw URL, resolves the raw URL against the base, and returns the resolved URL.
The NormalizeURL function normalizes a given URL by ensuring it has a valid scheme, hostname, and path,
while removing any user info or fragment. The ProcessLinks function takes a base URL and a list of links,
resolves and normalizes them, and returns a list of unique, valid URLs.
*/

package crawler

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// url resolution
func ResolveURL(baseURL, rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	if rawURL == "" {
		return "", fmt.Errorf("empty URL")
	}

	if strings.HasPrefix(rawURL, "#") {
		return "", fmt.Errorf("fragment-only URL: %s", rawURL)
	}

	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid base URL: %w", err)
	}

	ref, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid raw URL: %w", err)
	}

	resolved := base.ResolveReference(ref)

	return resolved.String(), nil
}

// url normalization
func NormalizeURL(rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	u.Scheme = strings.ToLower(u.Scheme)

	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported URL scheme: %s", u.Scheme)
	}

	hostname := strings.ToLower(u.Hostname())
	port := u.Port()

	if hostname == "" {
		return "", fmt.Errorf("missing hostname in URL: %s", rawURL)
	}

	if u.User != nil {
		return "", fmt.Errorf("user info not allowed in URL: %s", rawURL)
	}

	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}

	if port != "" {
		u.Host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		u.Host = "[" + hostname + "]"
	} else {
		u.Host = hostname
	}

	u.Fragment = ""
	u.RawFragment = ""

	if u.Path == "" {
		u.Path = "/"
	}

	return u.String(), nil
}

// takes a base URL and a list of links, resolves and normalizes them, and returns a list of unique, valid URLs
func ProcessLinks(baseURL string, links []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(links))

	for _, link := range links {
		resolved, err := ResolveURL(baseURL, link)
		if err != nil {
			continue
		}

		normalized, err := NormalizeURL(resolved)
		if err != nil {
			continue
		}

		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}

	return result
}
