package search

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"search-engine/internal/retrieval"
)

func TestEngineSearchContextEquivalence(t *testing.T) {
	engine := createTestEngine(t)

	opts := retrieval.DefaultAdaptiveSearchOptions()

	queries := []string{
		"go",
		"rust",
		"fast",
		"go fast",
		"nonexistentterm",
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			expected, err := engine.Search(
				query,
				"en",
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			actual, err := engine.SearchContext(
				context.Background(),
				query,
				"en",
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(
				withoutTimings(expected),
				withoutTimings(actual),
			) {
				t.Fatal("context-aware search differs from original search")
			}
		})
	}
}

func TestEngineSearchContextCancelled(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	response, err := engine.SearchContext(
		ctx,
		"go",
		"en",
		retrieval.DefaultAdaptiveSearchOptions(),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected context cancellation, got %v",
			err,
		)
	}

	if len(response.Results) != 0 {
		t.Fatal("cancelled search returned results")
	}
}

func TestEngineSearchContextExpiredDeadline(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)

	defer cancel()

	response, err := engine.SearchContext(
		ctx,
		"go",
		"en",
		retrieval.DefaultAdaptiveSearchOptions(),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"expected deadline error, got %v",
			err,
		)
	}

	if len(response.Results) != 0 {
		t.Fatal("expired search returned results")
	}
}

func TestEngineSearchContextActiveDeadline(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	response, err := engine.SearchContext(
		ctx,
		"go",
		"en",
		retrieval.DefaultAdaptiveSearchOptions(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 2 {
		t.Fatal("incorrect search results")
	}
}

func TestEngineSearchContextRecovery(t *testing.T) {
	engine := createTestEngine(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	opts := retrieval.DefaultAdaptiveSearchOptions()

	_, err := engine.SearchContext(
		ctx,
		"go",
		"en",
		opts,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancelled search")
	}

	response, err := engine.SearchContext(
		context.Background(),
		"go",
		"en",
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	if response.TotalMatches != 2 {
		t.Fatal("engine did not recover after cancellation")
	}
}

func TestEngineSearchContextStrategies(t *testing.T) {
	engine := createTestEngine(t)

	strategies := []retrieval.RetrievalStrategy{
		retrieval.StrategyAuto,
		retrieval.StrategyReference,
		retrieval.StrategyDAAT,
		retrieval.StrategyMaxScore,
		retrieval.StrategyWAND,
		retrieval.StrategyBlockMax,
	}

	for _, strategy := range strategies {
		t.Run(string(strategy), func(t *testing.T) {
			opts := retrieval.DefaultAdaptiveSearchOptions()

			opts.Mode = "or"
			opts.Strategy = strategy
			opts.RequireExactCount = false

			expected, err := engine.Search(
				"go fast",
				"en",
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)

			defer cancel()

			actual, err := engine.SearchContext(
				ctx,
				"go fast",
				"en",
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(
				withoutTimings(expected),
				withoutTimings(actual),
			) {
				t.Fatal("context-aware strategy mismatch")
			}
		})
	}
}

func BenchmarkEngineSearchContext(b *testing.B) {
	engine := loadBenchmarkEngine(b)

	opts := retrieval.DefaultAdaptiveSearchOptions()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := engine.SearchContext(
			ctx,
			"new york",
			"en",
			opts,
		); err != nil {
			b.Fatal(err)
		}
	}

	b.StopTimer()

	b.ReportMetric(
		float64(b.N)/b.Elapsed().Seconds(),
		"queries/sec",
	)
}

func BenchmarkEngineCancelledSearch(b *testing.B) {
	engine := loadBenchmarkEngine(b)

	opts := retrieval.DefaultAdaptiveSearchOptions()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	b.ReportAllocs()

	for b.Loop() {
		_, err := engine.SearchContext(
			ctx,
			"new york",
			"en",
			opts,
		)

		if !errors.Is(err, context.Canceled) {
			b.Fatal("expected cancelled search")
		}
	}
}
