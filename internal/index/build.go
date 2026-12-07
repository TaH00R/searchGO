package index

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	storage "search-engine/internal/corpus"
	"search-engine/internal/document"
)

type BuildStats struct {
	Read       int
	Indexed    int
	Duplicates int
	Empty      int
}

func Build(source io.Reader, cfg document.Config) (*InvertedIndex, BuildStats, error) {
	idx := New()
	processor := document.NewProcessor(cfg)
	seen := make(map[[32]byte]struct{})
	var stats BuildStats

	scanner := bufio.NewScanner(source)
	scanner.Buffer(make([]byte, 64*1024), storage.MaxRecoveryRecordBytes)

	for scanner.Scan() {
		stats.Read++
		var stored storage.Document
		if err := json.Unmarshal(scanner.Bytes(), &stored); err != nil {
			return nil, stats, fmt.Errorf("decode document on line %d: %w", stats.Read, err)
		}

		processed, err := processor.ProcessDocument(document.Document{
			URL:      stored.URL,
			Title:    stored.Title,
			Content:  stored.Text,
			Language: stored.Language,
		})
		if errors.Is(err, document.ErrEmptyContent) || errors.Is(err, document.ErrNoIndexableTerms) {
			stats.Empty++
			continue
		}
		if err != nil {
			return nil, stats, fmt.Errorf("analyze document on line %d: %w", stats.Read, err)
		}

		fingerprint := processed.Document.Hash
		if _, exists := seen[fingerprint]; exists {
			stats.Duplicates++
			continue
		}

		seen[fingerprint] = struct{}{}
		idx.AddDocument(processed)
		stats.Indexed++
	}

	if err := scanner.Err(); err != nil {
		return nil, stats, fmt.Errorf("read corpus after line %d: %w", stats.Read, err)
	}

	return idx, stats, nil
}
