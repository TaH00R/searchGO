package retrieval

import (
	"math/rand"
	"sort"
	"testing"

	"search-engine/internal/index"
)

func iteratorTestPostings() []index.Posting {
	return []index.Posting{
		{DocID: 2, Frequency: 1},
		{DocID: 5, Frequency: 3},
		{DocID: 8, Frequency: 2},
		{DocID: 12, Frequency: 1},
		{DocID: 19, Frequency: 4},
		{DocID: 25, Frequency: 2},
	}
}

func TestPostingIteratorTraversal(t *testing.T) {
	postings := iteratorTestPostings()
	it := newTestPostingIterator(postings)

	for i, expected := range postings {
		if !it.Valid() {
			t.Fatalf("iterator exhausted at %d", i)
		}

		if it.Current() != expected {
			t.Fatalf("unexpected posting at %d", i)
		}

		if it.DocID() != expected.DocID {
			t.Fatal("incorrect document ID")
		}

		if it.Remaining() != len(postings)-i {
			t.Fatal("incorrect remaining count")
		}

		it.Next()
	}

	if it.Valid() {
		t.Fatal("iterator should be exhausted")
	}

	it.Next()

	if it.Remaining() != 0 {
		t.Fatal("exhausted iterator moved past end")
	}
}

func TestPostingIteratorEmpty(t *testing.T) {
	it := newTestPostingIterator(nil)

	if it.Valid() {
		t.Fatal("empty iterator is valid")
	}

	if it.Advance(10) {
		t.Fatal("advance succeeded on empty iterator")
	}

	it.Next()

	if it.Remaining() != 0 {
		t.Fatal("incorrect remaining count")
	}
}

func TestPostingIteratorAdvance(t *testing.T) {
	cases := []struct {
		name   string
		target uint32
		docID  uint32
		valid  bool
	}{
		{"BeforeFirst", 0, 2, true},
		{"First", 2, 2, true},
		{"Between", 6, 8, true},
		{"Exact", 12, 12, true},
		{"NearEnd", 20, 25, true},
		{"Last", 25, 25, true},
		{"BeyondEnd", 26, 0, false},
		{"Maximum", ^uint32(0), 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := newTestPostingIterator(iteratorTestPostings())

			if it.Advance(tc.target) != tc.valid {
				t.Fatal("incorrect advance status")
			}

			if tc.valid && it.DocID() != tc.docID {
				t.Fatalf(
					"expected %d, got %d",
					tc.docID,
					it.DocID(),
				)
			}
		})
	}
}

func TestPostingIteratorMonotonic(t *testing.T) {
	it := newTestPostingIterator(iteratorTestPostings())

	it.Advance(12)
	it.Advance(5)

	if it.DocID() != 12 {
		t.Fatal("iterator moved backwards")
	}

	it.Advance(100)

	if it.Advance(2) {
		t.Fatal("exhausted iterator became valid")
	}
}

func TestPostingIteratorIndependent(t *testing.T) {
	postings := iteratorTestPostings()

	a := newTestPostingIterator(postings)
	b := newTestPostingIterator(postings)

	a.Advance(19)
	b.Next()

	if a.DocID() != 19 || b.DocID() != 5 {
		t.Fatal("iterator positions are not independent")
	}
}

func TestPostingIteratorRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	for trial := 0; trial < 2000; trial++ {
		n := rng.Intn(2048)
		postings := make([]index.Posting, n)

		var docID uint32

		for i := range postings {
			docID += uint32(rng.Intn(10) + 1)

			postings[i] = index.Posting{
				DocID:     docID,
				Frequency: 1,
			}
		}

		it := newTestPostingIterator(postings)
		expected := 0

		for step := 0; step < 128; step++ {
			target := uint32(rng.Intn(int(docID) + 20))
			start := expected

			expected = start + sort.Search(
				len(postings)-start,
				func(i int) bool {
					return postings[start+i].DocID >= target
				},
			)

			valid := it.Advance(target)

			if valid != (expected < len(postings)) {
				t.Fatalf("trial %d: invalid status", trial)
			}

			if it.position != expected {
				t.Fatalf(
					"trial %d: expected %d, got %d",
					trial,
					expected,
					it.position,
				)
			}
		}
	}
}

func TestPostingIteratorAllBoundaries(t *testing.T) {
	for n := 0; n <= 128; n++ {
		postings := make([]index.Posting, n)

		for i := range postings {
			postings[i] = index.Posting{
				DocID:     uint32(i * 2),
				Frequency: 1,
			}
		}

		for start := 0; start <= n; start++ {
			for target := 0; target <= 2*n+2; target++ {
				it := newTestPostingIterator(postings)
				it.position = start

				expected := start + sort.Search(
					n-start,
					func(i int) bool {
						return postings[start+i].DocID >= uint32(target)
					},
				)

				valid := it.Advance(uint32(target))

				if it.position != expected ||
					valid != (expected < n) {
					t.Fatalf(
						"n=%d start=%d target=%d expected=%d got=%d",
						n,
						start,
						target,
						expected,
						it.position,
					)
				}
			}
		}
	}
}

func FuzzPostingIteratorAdvance(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4}, uint32(5), uint32(0))
	f.Add([]byte{}, uint32(0), uint32(0))
	f.Add([]byte{255, 1, 0}, ^uint32(0), uint32(1))

	f.Fuzz(func(t *testing.T, gaps []byte, target, offset uint32) {
		if len(gaps) > 4096 {
			t.Skip()
		}

		postings := make([]index.Posting, len(gaps))
		var docID uint32

		for i, gap := range gaps {
			docID += uint32(gap) + 1

			postings[i] = index.Posting{
				DocID:     docID,
				Frequency: 1,
			}
		}

		start := int(offset % uint32(len(postings)+1))

		it := newTestPostingIterator(postings)
		it.position = start

		expected := start + sort.Search(
			len(postings)-start,
			func(i int) bool {
				return postings[start+i].DocID >= target
			},
		)

		valid := it.Advance(target)

		if it.position != expected ||
			valid != (expected < len(postings)) {
			t.Fatal("advance differs from binary search")
		}
	})
}

func BenchmarkPostingIteratorAdvance(b *testing.B) {
	postings := make([]index.Posting, 100000)

	for i := range postings {
		postings[i] = index.Posting{
			DocID:     uint32(i * 2),
			Frequency: 1,
		}
	}

	cases := []struct {
		name   string
		target uint32
	}{
		{"Near", 4},
		{"Medium", 200},
		{"Far", 20000},
		{"VeryFar", 180000},
		{"BeyondEnd", 300000},
	}

	for _, tc := range cases {
		b.Run(tc.name+"/Gallop", func(b *testing.B) {
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				it := newTestPostingIterator(postings)

				if it.Advance(tc.target) {
					iteratorBenchmarkSink = it.position
				} else {
					iteratorBenchmarkSink = len(postings)
				}
			}
		})

		b.Run(tc.name+"/Binary", func(b *testing.B) {
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				iteratorBenchmarkSink = sort.Search(
					len(postings),
					func(j int) bool {
						return postings[j].DocID >= tc.target
					},
				)
			}
		})
	}
}

var iteratorBenchmarkSink int
