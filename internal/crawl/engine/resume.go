package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	storage "search-engine/internal/corpus"
	"search-engine/internal/crawl/sitemap"
)

func CrawlConfigFingerprint(
	config Config,
) (string, error) {
	settings := struct {
		Seeds                  []string
		AllowedOrigins         []string
		MaxDepth               int
		MaxDiscovered          int
		MaxDiscoveredPerOrigin int
		RetryPolicy            *RetryPolicy
		TrapPolicy             *TrapPolicy
		EnableSitemaps         bool
		SitemapPolicy          *sitemap.SitemapPolicy
		SitemapTimeout         int64
	}{
		Seeds:                  config.Seeds,
		AllowedOrigins:         config.AllowedOrigins,
		MaxDepth:               config.MaxDepth,
		MaxDiscovered:          config.MaxDiscovered,
		MaxDiscoveredPerOrigin: config.MaxDiscoveredPerOrigin,
		RetryPolicy:            config.RetryPolicy,
		TrapPolicy:             config.TrapPolicy,
		EnableSitemaps:         config.EnableSitemaps,
		SitemapPolicy:          config.SitemapPolicy,
		SitemapTimeout:         int64(config.SitemapTimeout),
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(data)

	return hex.EncodeToString(hash[:]), nil
}

func validatePersistentDocument(
	doc storage.Document,
	targetURL string,
	nextID uint64,
) error {
	if doc.URL != targetURL {
		return fmt.Errorf(
			"document URL differs from claimed task",
		)
	}

	if doc.ContentHash != "" &&
		doc.ContentHash != storage.ContentHash(doc.Text) {

		return fmt.Errorf(
			"invalid document content hash",
		)
	}

	doc.ID = nextID
	doc.ContentHash = storage.ContentHash(doc.Text)

	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}

	if len(data)+1 > storage.MaxRecoveryRecordBytes {
		return fmt.Errorf(
			"document exceeds recovery record limit",
		)
	}

	return nil
}
