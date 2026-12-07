package retrieval

import (
	"reflect"
	"testing"

	"search-engine/internal/index"
)

func FuzzRetrievalEquivalence(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6}, uint8(10))
	f.Add([]byte{255, 255, 0, 1}, uint8(1))
	f.Add([]byte{}, uint8(0))
	f.Add([]byte{0, 0, 0, 0}, uint8(100))

	f.Fuzz(func(t *testing.T, data []byte, control uint8) {
		if len(data) > 2048 {
			t.Skip()
		}

		vocabulary := []string{
			"go",
			"rust",
			"search",
			"engine",
			"network",
			"query",
		}

		n := 1 + len(data)/6

		fixture := &indexFixture{
			documents: make([]index.Document, n),
			terms:     make(map[string][]index.Posting),
		}

		for i := range fixture.documents {
			fixture.documents[i].Length = 100
		}

		for i, value := range data {
			docID := i / len(vocabulary)
			term := vocabulary[i%len(vocabulary)]

			if value%4 == 0 {
				continue
			}

			fixture.terms[term] = append(
				fixture.terms[term],
				index.Posting{
					DocID:     uint32(docID),
					Frequency: uint32(value%16) + 1,
				},
			)

			fixture.documents[docID].Length += uint32(value)
		}

		cfg := BM25Config{
			K1: float64(control%32) / 10,
			B:  float64(control%11) / 10,
		}

		ranker, err := NewBM25Ranker(fixture.build(), cfg)

		if err != nil {
			t.Fatal(err)
		}

		terms := make([]string, 0, 8)

		for i := 0; i < len(data) && i < 8; i++ {
			if data[i]%7 == 0 {
				terms = append(terms, "missing")
			} else {
				terms = append(
					terms,
					vocabulary[int(data[i])%len(vocabulary)],
				)
			}
		}

		k := int(control%32) + 1

		opts := SearchOptions{
			Mode:  "or",
			Rank:  "bm25",
			Limit: k,
		}

		expected, err := ranker.ExecuteReference(
			terms,
			opts,
		)

		if err != nil {
			t.Fatal(err)
		}

		daat, err := ranker.Execute(terms, opts)

		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(expected, daat) {
			t.Fatal("OR DAAT mismatch")
		}

		assertMaxScoreEquivalent(
			t,
			ranker,
			terms,
			k,
		)

		assertWANDEquivalent(
			t,
			ranker,
			terms,
			k,
		)

		blockSize := int(control%32) + 1

		bmw, err := NewBlockMaxRanker(
			ranker,
			blockSize,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertBlockMaxEquivalent(
			t,
			bmw,
			terms,
			k,
		)

		opts.Mode = "and"

		expected, err = ranker.ExecuteReference(
			terms,
			opts,
		)

		if err != nil {
			t.Fatal(err)
		}

		daat, err = ranker.Execute(terms, opts)

		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(expected, daat) {
			t.Fatal("AND DAAT mismatch")
		}
	})
}
