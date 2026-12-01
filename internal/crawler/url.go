package crawler

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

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

	stripTrackingParameters(u)

	return u.String(), nil
}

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

func isTrackingParameter(key string) bool {
	key = strings.ToLower(key)

	if strings.HasPrefix(key, "utm_") {
		return true
	}

	switch key {
	case "fbclid",
		"gclid",
		"dclid",
		"msclkid",
		"mc_cid",
		"mc_eid":

		return true
	}

	return false
}

func stripTrackingParameters(u *url.URL) {
	if u.RawQuery == "" {
		return
	}

	parts := strings.Split(u.RawQuery, "&")
	retained := make([]string, 0, len(parts))

	for _, part := range parts {
		key, _, _ := strings.Cut(part, "=")

		decoded, err := url.QueryUnescape(key)

		if err == nil && isTrackingParameter(decoded) {
			continue
		}

		retained = append(retained, part)
	}

	u.RawQuery = strings.Join(retained, "&")

	if u.RawQuery == "" {
		u.ForceQuery = false
	}
}
