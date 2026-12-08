package retrieval

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestReferenceContextEquivalence(t *testing.T) {
	r := loadContextRanker(t)
	queries := [][]string{{"new", "york"}, {"market"}, {"stock", "market"}, {"united", "states"}, {"technology"}, {"nonexistentterm"}, {"new", "new", "york"}, {"new", "nonexistentterm"}, {}}
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			t.Run(rank+"/"+mode, func(t *testing.T) {
				opts := DefaultSearchOptions()
				opts.Rank = rank
				opts.Mode = mode
				for _, terms := range queries {
					want, err := r.ExecuteReference(terms, opts)
					if err != nil {
						t.Fatal(err)
					}
					ctx, cancel := context.WithCancel(context.Background())
					got, err := r.ExecuteReferenceContext(ctx, terms, opts)
					cancel()
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(want, got) {
						t.Fatalf("terms=%v want=%v got=%v", terms, want, got)
					}
				}
			})
		}
	}
}
func TestReferenceContextCancelled(t *testing.T) {
	r := loadContextRanker(t)
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		opts := DefaultSearchOptions()
		opts.Rank = rank
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := r.ExecuteReferenceContext(ctx, []string{"new", "york"}, opts)
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, SearchResponse{}) {
			t.Fatalf("rank=%s response=%v error=%v", rank, got, err)
		}
	}
}
func TestReferenceContextMidExecution(t *testing.T) {
	r := loadContextRanker(t)
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			t.Run(rank+"/"+mode, func(t *testing.T) {
				opts := DefaultSearchOptions()
				opts.Rank = rank
				opts.Mode = mode
				ctx := newCheckpointContext(6)
				defer ctx.cancel()
				got, err := r.ExecuteReferenceContext(ctx, []string{"new", "york"}, opts)
				if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, SearchResponse{}) {
					t.Fatalf("response=%v error=%v", got, err)
				}
			})
		}
	}
}
func TestReferenceContextScoringCancellation(t *testing.T) {
	r := loadContextRanker(t)
	terms := []string{"new", "york"}
	for _, rank := range []string{"bm25", "tfidf"} {
		t.Run(rank, func(t *testing.T) {
			ctx := newCheckpointContext(5)
			defer ctx.cancel()
			var scores map[uint32]float64
			var err error
			if rank == "bm25" {
				scores, err = r.accumulateScoresContext(ctx, terms)
			} else {
				scores, err = accumulateTFIDFScoresContext(ctx, r.index, terms)
			}
			if !errors.Is(err, context.Canceled) || scores != nil {
				t.Fatal("expected cancellation without partial scores")
			}
		})
	}
}
func TestReferenceContextTopKCancellation(t *testing.T) {
	scores := make(map[uint32]float64, 10000)
	for i := 0; i < 10000; i++ {
		scores[uint32(i)] = float64(i)
	}
	ctx := newCheckpointContext(5)
	defer ctx.cancel()
	got, err := selectTopKContext(ctx, scores, 10)
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("expected cancellation without partial results")
	}
}
func TestReferenceContextRecovery(t *testing.T) {
	r := loadContextRanker(t)
	terms := []string{"new", "york"}
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		opts := DefaultSearchOptions()
		opts.Rank = rank
		want, err := r.ExecuteReference(terms, opts)
		if err != nil {
			t.Fatal(err)
		}
		ctx := newCheckpointContext(5)
		_, err = r.ExecuteReferenceContext(ctx, terms, opts)
		ctx.cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatal("expected cancellation")
		}
		active, cancel := context.WithCancel(context.Background())
		got, err := r.ExecuteReferenceContext(active, terms, opts)
		cancel()
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("recovery failed: %v", err)
		}
	}
}
func TestAdaptiveReferenceContext(t *testing.T) {
	r := loadContextAdaptive(t)
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		opts := DefaultAdaptiveSearchOptions()
		opts.Rank = rank
		opts.Strategy = StrategyReference
		ctx := newCheckpointContext(8)
		got, err := r.ExecuteContext(ctx, []string{"new", "york"}, opts)
		ctx.cancel()
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, AdaptiveSearchResponse{}) {
			t.Fatalf("rank=%s response=%v error=%v", rank, got, err)
		}
	}
}
func BenchmarkReferenceContext(b *testing.B) {
	r := loadContextRanker(b)
	terms := []string{"new", "york"}
	for _, rank := range []string{"bm25", "tfidf", "boolean"} {
		for _, mode := range []string{"and", "or"} {
			opts := DefaultSearchOptions()
			opts.Rank = rank
			opts.Mode = mode
			b.Run(rank+"/"+mode+"/Original", func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := r.ExecuteReference(terms, opts); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run(rank+"/"+mode+"/Cancellable", func(b *testing.B) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := r.ExecuteReferenceContext(ctx, terms, opts); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
