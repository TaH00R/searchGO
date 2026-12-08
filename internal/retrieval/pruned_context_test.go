package retrieval

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func loadContextAdaptive(t testing.TB) *AdaptiveRanker {
	t.Helper()

	ranker := loadContextRanker(t)

	adaptive, err := NewAdaptiveRanker(
		ranker,
		DefaultPlannerConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return adaptive
}

func prunedStrategies() []RetrievalStrategy {
	return []RetrievalStrategy{
		StrategyMaxScore,
		StrategyWAND,
		StrategyBlockMax,
	}
}

func prunedOptions(
	strategy RetrievalStrategy,
) AdaptiveSearchOptions {
	opts := DefaultAdaptiveSearchOptions()

	opts.Mode = "or"
	opts.Strategy = strategy
	opts.RequireExactCount = false

	return opts
}

func TestPrunedContextEquivalence(t *testing.T) {
	adaptive := loadContextAdaptive(t)

	queries := [][]string{
		{"new", "york"},
		{"market"},
		{"stock", "market"},
		{"new", "york", "market", "technology"},
		{"united", "states"},
		{"nonexistentterm"},
	}

	for _, strategy := range prunedStrategies() {
		t.Run(string(strategy), func(t *testing.T) {
			opts := prunedOptions(strategy)

			for _, terms := range queries {
				expected, err := adaptive.Execute(
					terms,
					opts,
				)

				if err != nil {
					t.Fatal(err)
				}

				ctx, cancel := context.WithCancel(
					context.Background(),
				)

				actual, err := adaptive.ExecuteContext(
					ctx,
					terms,
					opts,
				)

				cancel()

				if err != nil {
					t.Fatal(err)
				}

				if !reflect.DeepEqual(expected, actual) {
					t.Fatalf(
						"response mismatch for %v",
						terms,
					)
				}
			}
		})
	}
}

func TestPrunedContextCancelled(t *testing.T) {
	adaptive := loadContextAdaptive(t)

	for _, strategy := range prunedStrategies() {
		t.Run(string(strategy), func(t *testing.T) {
			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			cancel()

			response, err := adaptive.ExecuteContext(
				ctx,
				[]string{"new", "york"},
				prunedOptions(strategy),
			)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf(
					"expected cancellation, got %v",
					err,
				)
			}

			if len(response.Results) != 0 ||
				response.DocumentsScored != 0 {
				t.Fatal("cancelled search returned partial response")
			}
		})
	}
}

func TestPrunedContextMidExecution(t *testing.T) {
	adaptive := loadContextAdaptive(t)

	terms := []string{
		"new",
		"york",
		"market",
		"technology",
	}

	for _, strategy := range prunedStrategies() {
		t.Run(string(strategy), func(t *testing.T) {
			opts := prunedOptions(strategy)
			opts.Limit = adaptive.ranker.documentCount

			ctx := newCheckpointContext(6)
			defer ctx.cancel()

			response, err := adaptive.ExecuteContext(
				ctx,
				terms,
				opts,
			)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf(
					"expected mid-execution cancellation, got %v",
					err,
				)
			}

			if len(response.Results) != 0 ||
				response.DocumentsScored != 0 {
				t.Fatal("partial response escaped cancellation")
			}

			if ctx.checks.Load() < 6 {
				t.Fatal("cancellation checkpoint was not reached")
			}
		})
	}
}

func TestPrunedContextRecovery(t *testing.T) {
	adaptive := loadContextAdaptive(t)

	terms := []string{
		"new",
		"york",
		"market",
		"technology",
	}

	for _, strategy := range prunedStrategies() {
		t.Run(string(strategy), func(t *testing.T) {
			opts := prunedOptions(strategy)

			expected, err := adaptive.Execute(
				terms,
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			cancelOpts := opts
			cancelOpts.Limit =
				adaptive.ranker.documentCount

			ctx := newCheckpointContext(6)
			defer ctx.cancel()

			_, err = adaptive.ExecuteContext(
				ctx,
				terms,
				cancelOpts,
			)

			if !errors.Is(err, context.Canceled) {
				t.Fatal("expected cancellation")
			}

			actual, err := adaptive.ExecuteContext(
				context.Background(),
				terms,
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(expected, actual) {
				t.Fatal("ranker changed after cancelled search")
			}
		})
	}
}

func TestPrunedContextSingleTerm(t *testing.T) {
	adaptive := loadContextAdaptive(t)

	opts := prunedOptions(StrategyWAND)
	opts.Limit = adaptive.ranker.documentCount

	ctx := newCheckpointContext(6)
	defer ctx.cancel()

	response, err := adaptive.ExecuteContext(
		ctx,
		[]string{"york"},
		opts,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected cancellation through DAAT fallback, got %v",
			err,
		)
	}

	if len(response.Results) != 0 {
		t.Fatal("fallback returned partial results")
	}
}

func BenchmarkPrunedContext(b *testing.B) {
	adaptive := loadContextAdaptive(b)

	terms := []string{
		"new",
		"york",
		"market",
		"technology",
	}

	for _, strategy := range prunedStrategies() {
		b.Run(string(strategy), func(b *testing.B) {
			opts := prunedOptions(strategy)

			b.Run("Background", func(b *testing.B) {
				ctx := context.Background()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					if _, err := adaptive.ExecuteContext(
						ctx,
						terms,
						opts,
					); err != nil {
						b.Fatal(err)
					}
				}
			})

			b.Run("Cancellable", func(b *testing.B) {
				ctx, cancel := context.WithCancel(
					context.Background(),
				)

				defer cancel()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					if _, err := adaptive.ExecuteContext(
						ctx,
						terms,
						opts,
					); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func BenchmarkPrunedContextCancellation(b *testing.B) {
	adaptive := loadContextAdaptive(b)

	terms := []string{
		"new",
		"york",
		"market",
		"technology",
	}

	for _, strategy := range prunedStrategies() {
		b.Run(string(strategy), func(b *testing.B) {
			opts := prunedOptions(strategy)
			opts.Limit = 1000

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				ctx := newCheckpointContext(5)

				_, err := adaptive.ExecuteContext(
					ctx,
					terms,
					opts,
				)

				ctx.cancel()

				if !errors.Is(err, context.Canceled) {
					b.Fatalf(
						"expected cancellation, got %v",
						err,
					)
				}
			}
		})
	}
}
