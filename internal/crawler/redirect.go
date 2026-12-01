package crawler

import (
	"net/http"
	"search-engine/internal/urlutil"
)

func isRedirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func resolveRedirect(source, location string) (string, error) {
	resolved, err := urlutil.ResolveURL(source, location)
	if err != nil {
		return "", err
	}
	return urlutil.NormalizeURL(resolved)
}
