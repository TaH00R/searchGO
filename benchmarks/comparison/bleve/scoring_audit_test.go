package comparison

import (
	"encoding/json"
	"github.com/blevesearch/bleve/v2"
	"os"
	"testing"
)

func TestWindowsScoringAudit(t *testing.T) {
	path := os.Getenv("SEARCH_BENCH_CORPUS")
	if path == "" {
		path = "../../../data/ag-news.jsonl"
	}
	docs := suiteRead(t, path)
	total := 0
	min, max := len(docs[0].Analysis.Tokens), 0
	for _, d := range docs {
		n := len(d.Analysis.Tokens)
		total += n
		if n < min {
			min = n
		}
		if n > max {
			max = n
		}
	}
	t.Logf("documents=%d tokens=%d avg_tokens=%.9f min=%d max=%d", len(docs), total, float64(total)/float64(len(docs)), min, max)
	f := buildFixture(t)
	for _, q := range []string{"computer", "the", "new york"} {
		terms := f.processor.AnalyzeQuery(q, "en")
		req := bleve.NewSearchRequestOptions(makeBleveQuery(terms, "or"), 3, 0, true)
		result, e := f.bleve.Search(req)
		require(t, e)
		for _, h := range result.Hits {
			v, e := json.Marshal(h.Expl)
			require(t, e)
			t.Logf("query=%q id=%s score=%.12g explanation=%s", q, h.ID, h.Score, v)
		}
	}
}
