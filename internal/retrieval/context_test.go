package retrieval

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"

	"search-engine/internal/index/indextest"
)

type checkpointContext struct {
	context.Context
	cancel   context.CancelFunc
	checks   atomic.Int64
	cancelAt int64
}

func newCheckpointContext(
	cancelAt int64,
) *checkpointContext {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	return &checkpointContext{
		Context:  ctx,
		cancel:   cancel,
		cancelAt: cancelAt,
	}
}

func (c *checkpointContext) Err() error {
	if c.checks.Add(1) >= c.cancelAt {
		c.cancel()
	}

	return c.Context.Err()
}

func loadContextRanker(t testing.TB) *BM25Ranker {
	t.Helper()

	idx, _ := indextest.LoadCorpus(t)

	ranker, err := NewBM25Ranker(
		idx,
		DefaultBM25Config(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return ranker
}

func TestDAATContextEquivalence(t *testing.T) {
	ranker := loadContextRanker(t)

	queries := [][]string{
		{"new", "york"},
		{"market"},
		{"stock", "market"},
		{"united", "states"},
		{"technology"},
		{"nonexistentterm"},
	}

	for _, mode := range []string{"and", "or"} {
		for _, terms := range queries {
			opts := DefaultSearchOptions()
			opts.Mode = mode

			expected, err := ranker.Execute(
				terms,
				opts,
			)

			if err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			actual, err := ranker.ExecuteContext(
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
					"result mismatch: mode=%s terms=%v",
					mode,
					terms,
				)
			}
		}
	}
}

func TestDAATContextCancelled(t *testing.T) {
	ranker := loadContextRanker(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	for _, mode := range []string{"and", "or"} {
		opts := DefaultSearchOptions()
		opts.Mode = mode

		response, err := ranker.ExecuteContext(
			ctx,
			[]string{"new", "york"},
			opts,
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"expected cancellation, got %v",
				err,
			)
		}

		if response.TotalMatches != 0 ||
			len(response.Results) != 0 {
			t.Fatal("cancelled search returned partial results")
		}
	}
}

func TestDAATContextMidExecution(t *testing.T) {
	ranker := loadContextRanker(t)

	for _, mode := range []string{"and", "or"} {
		t.Run(mode, func(t *testing.T) {
			ctx := newCheckpointContext(5)
			defer ctx.cancel()

			terms := []string{"new", "york"}

			var response SearchResponse
			var err error

			switch mode {
			case "and":
				response, err =
					ranker.executeANDDAATContext(
						ctx,
						terms,
						10,
					)

			case "or":
				response, err =
					ranker.executeORDAATContext(
						ctx,
						terms,
						10,
					)
			}

			if !errors.Is(err, context.Canceled) {
				t.Fatalf(
					"expected mid-execution cancellation, got %v",
					err,
				)
			}

			if response.TotalMatches != 0 ||
				len(response.Results) != 0 {
				t.Fatal("partial results escaped cancellation")
			}

			if ctx.checks.Load() < 5 {
				t.Fatal("cancellation checkpoint was not reached")
			}
		})
	}
}

func TestDAATContextRecovery(t *testing.T) {
	ranker := loadContextRanker(t)

	opts := DefaultSearchOptions()
	terms := []string{"new", "york"}

	expected, err := ranker.Execute(
		terms,
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	ctx := newCheckpointContext(5)
	defer ctx.cancel()

	_, err = ranker.ExecuteContext(
		ctx,
		terms,
		opts,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation")
	}

	actual, err := ranker.ExecuteContext(
		context.Background(),
		terms,
		opts,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(expected, actual) {
		t.Fatal("ranker state changed after cancellation")
	}
}

func TestAdaptiveContextDAATCancellation(t *testing.T) {
	ranker := loadContextRanker(t)

	adaptive, err := NewAdaptiveRanker(
		ranker,
		DefaultPlannerConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{"and", "or"} {
		t.Run(mode, func(t *testing.T) {
			opts := DefaultAdaptiveSearchOptions()
			opts.Mode = mode
			opts.Strategy = StrategyDAAT

			ctx := newCheckpointContext(8)
			defer ctx.cancel()

			response, err := adaptive.ExecuteContext(
				ctx,
				[]string{"new", "york"},
				opts,
			)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf(
					"expected cancellation, got %v",
					err,
				)
			}

			if response.TotalMatches != 0 ||
				len(response.Results) != 0 {
				t.Fatal("adaptive execution returned partial results")
			}
		})
	}
}

func BenchmarkDAATContext(b *testing.B) {
	ranker := loadContextRanker(b)

	for _, mode := range []string{"and", "or"} {
		b.Run(mode, func(b *testing.B) {
			opts := DefaultSearchOptions()
			opts.Mode = mode

			terms := []string{"new", "york"}

			b.Run("Background", func(b *testing.B) {
				ctx := context.Background()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					if _, err := ranker.ExecuteContext(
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
					if _, err := ranker.ExecuteContext(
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

func BenchmarkDAATMidExecutionCancellation(b *testing.B) {
	ranker := loadContextRanker(b)

	for _, mode := range []string{"and", "or"} {
		b.Run(mode, func(b *testing.B) {
			opts := DefaultSearchOptions()
			opts.Mode = mode

			terms := []string{"new", "york"}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				ctx := newCheckpointContext(5)

				_, err := ranker.ExecuteContext(
					ctx,
					terms,
					opts,
				)

				ctx.cancel()

				if !errors.Is(err, context.Canceled) {
					b.Fatal("expected cancellation")
				}
			}
		})
	}
}
