package search

import (
	"reflect"
	"sync"
	"testing"
)

func TestSuggestionCompletion(t *testing.T) {
	engine := createTestEngine(t)

	got := engine.Suggest("go fa", 5)

	if len(got) == 0 {
		t.Fatal("expected suggestions")
	}

	if got[0].Query != "go fast" {
		t.Fatalf("unexpected suggestion: %q", got[0].Query)
	}

	if got[0].DocumentFrequency != 2 {
		t.Fatal("incorrect document frequency")
	}
}

func TestSuggestionFrequencyOrder(t *testing.T) {
	engine := createTestEngine(t)

	got := engine.Suggest("fa", 10)

	for i := 1; i < len(got); i++ {
		if got[i].DocumentFrequency >
			got[i-1].DocumentFrequency {
			t.Fatal("incorrect suggestion ordering")
		}
	}
}

func TestSuggestionEdgeCases(t *testing.T) {
	engine := createTestEngine(t)

	for _, input := range []string{
		"",
		"f",
		"go ",
		"zzzzzzzz",
		"go!",
	} {
		t.Run(input, func(t *testing.T) {
			got := engine.Suggest(input, 5)

			if len(got) != 0 {
				t.Fatalf("unexpected suggestions: %v", got)
			}
		})
	}
}

func TestSuggestionLimit(t *testing.T) {
	engine := createTestEngine(t)

	if got := engine.Suggest("fa", 0); len(got) != 0 {
		t.Fatal("expected empty suggestions")
	}

	if got := engine.Suggest("fa", 1); len(got) > 1 {
		t.Fatal("suggestion limit exceeded")
	}

	if got := engine.Suggest("fa", 100); len(got) > MaxSuggestions {
		t.Fatal("maximum suggestion limit exceeded")
	}
}

func TestSuggestionConcurrent(t *testing.T) {
	engine := createTestEngine(t)

	want := engine.Suggest("go fa", 5)

	var wg sync.WaitGroup

	for i := 0; i < 64; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 100; j++ {
				got := engine.Suggest("go fa", 5)

				if !reflect.DeepEqual(got, want) {
					t.Errorf("inconsistent suggestions")
					return
				}
			}
		}()
	}

	wg.Wait()
}

func BenchmarkSuggestionConcurrent(b *testing.B) {
	engine := createTestEngine(b)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			engine.Suggest("go fa", 5)
		}
	})
}
