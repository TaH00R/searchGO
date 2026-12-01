package urlutil

import (
	"fmt"
	"net/url"
)

func Origin(targetURL string) (string, error) {
	normalized, err := NormalizeURL(targetURL)
	if err != nil {
		return "", err
	}
	return NormalizedOrigin(normalized)
}

func NormalizedOrigin(normalized string) (string, error) {
	u, err := url.Parse(normalized)
	if err != nil {
		return "", err
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid normalized URL: %s", normalized)
	}
	return u.Scheme + "://" + u.Host, nil
}
