package comparison

import (
	"encoding/json"
	"github.com/blevesearch/bleve/v2"
	"math"
	"search-engine/internal/retrieval"
	"strconv"
	"testing"
)

func TestWindowsRanking(t *testing.T) {
	f := buildFixture(t)
	for _, mode := range []string{"and", "or"} {
		for _, q := range queries {
			terms := f.processor.AnalyzeQuery(q, "en")
			opts := makeOptions(mode)
			a, e := f.searchgo.Execute(terms, opts)
			require(t, e)
			opts.Strategy = retrieval.StrategyReference
			ref, e := f.searchgo.Execute(terms, opts)
			require(t, e)
			if a.TotalMatches != ref.TotalMatches || len(a.Results) != len(ref.Results) {
				t.Fatalf("reference mismatch %s %s", mode, q)
			}
			for i, h := range a.Results {
				r := ref.Results[i]
				if h.DocID != r.DocID || math.Abs(h.Score-r.Score) > 1e-9*math.Max(1, math.Abs(r.Score)) {
					t.Fatalf("reference ranking mismatch %s %s rank=%d", mode, q, i)
				}
			}
			req := bleve.NewSearchRequestOptions(makeBleveQuery(terms, mode), 10, 0, true)
			b, e := f.bleve.Search(req)
			require(t, e)
			if uint64(a.TotalMatches) != b.Total {
				t.Fatal("count mismatch")
			}
			for i, h := range a.Results {
				t.Logf("mode=%s query=%q engine=SearchGO rank=%d id=%s score=%.12g", mode, q, i+1, strconv.FormatUint(uint64(h.DocID), 10), h.Score)
			}
			for i, h := range b.Hits {
				ex, e := json.Marshal(h.Expl)
				require(t, e)
				t.Logf("mode=%s query=%q engine=Bleve rank=%d id=%s score=%.12g explanation=%s", mode, q, i+1, h.ID, h.Score, ex)
			}
		}
	}
}
