package search

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"search-engine/internal/retrieval"
)

func TestPrefixSearchEquivalent(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.AdaptiveSearchOptions{
		SearchOptions: retrieval.SearchOptions{
			Mode:  "and",
			Rank:  "bm25",
			Limit: 10,
		},
		Strategy: retrieval.StrategyAuto,
	}

	exact, err := engine.Search("go fast", "en", opts)
	if err != nil {
		t.Fatal(err)
	}

	prefix, err := engine.Search("go fas", "en", opts)
	if err != nil {
		t.Fatal(err)
	}

	if exact.Expanded {
		t.Fatal("exact query should not expand")
	}

	if !prefix.Expanded {
		t.Fatal("expected prefix expansion")
	}

	if prefix.TotalMatches != exact.TotalMatches {
		t.Fatalf(
			"got %d matches, want %d",
			prefix.TotalMatches,
			exact.TotalMatches,
		)
	}

	if !reflect.DeepEqual(prefix.Results, exact.Results) {
		t.Fatal("prefix ranking differs from exact ranking")
	}

	if !prefix.TotalMatchesExact {
		t.Fatal("expected exact match count")
	}
}

func TestPrefixSearchMissing(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.AdaptiveSearchOptions{
		SearchOptions: retrieval.SearchOptions{
			Mode:  "and",
			Rank:  "bm25",
			Limit: 10,
		},
		Strategy: retrieval.StrategyAuto,
	}

	response, err := engine.Search(
		"go zzzzzzzzz",
		"en",
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 0 {
		t.Fatal("unexpected matching documents")
	}

	if response.Expanded {
		t.Fatal("unknown term should not expand")
	}
}

func TestPrefixSearchCancelled(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	opts := retrieval.AdaptiveSearchOptions{
		SearchOptions: retrieval.SearchOptions{
			Mode:  "and",
			Rank:  "bm25",
			Limit: 10,
		},
		Strategy: retrieval.StrategyAuto,
	}

	_, err := engine.SearchContext(
		ctx,
		"go fas",
		"en",
		opts,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
