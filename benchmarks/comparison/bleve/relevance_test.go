package comparison

import (
	"bufio"
	"encoding/json"
	"github.com/blevesearch/bleve/v2"
	"math"
	"os"
	"path/filepath"
	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/retrieval"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type beirRow struct {
	ID    string `json:"_id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

func beirRead(t *testing.T, path string) []beirRow {
	t.Helper()
	f, e := os.Open(path)
	require(t, e)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 65536), 16*1024*1024)
	var rows []beirRow
	for s.Scan() {
		var r beirRow
		require(t, json.Unmarshal(s.Bytes(), &r))
		rows = append(rows, r)
	}
	require(t, s.Err())
	return rows
}
func relevanceMetrics(ids []string, qrels map[string]int) (float64, float64, float64) {
	var dcg, ideal, rr float64
	var found, total int
	grades := []int{}
	for _, g := range qrels {
		if g > 0 {
			total++
			grades = append(grades, g)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(grades)))
	for i, g := range grades {
		if i >= 10 {
			break
		}
		ideal += (math.Pow(2, float64(g)) - 1) / math.Log2(float64(i+2))
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		g := qrels[id]
		if g <= 0 {
			continue
		}
		if i < 100 {
			found++
		}
		if i < 10 {
			dcg += (math.Pow(2, float64(g)) - 1) / math.Log2(float64(i+2))
			if rr == 0 {
				rr = 1 / float64(i+1)
			}
		}
	}
	if ideal == 0 || total == 0 {
		return 0, 0, 0
	}
	return dcg / ideal, rr, float64(found) / float64(total)
}
func TestWindowsRelevance(t *testing.T) {
	dir := os.Getenv("SEARCH_BENCH_BEIR")
	if dir == "" {
		t.Skip("set SEARCH_BENCH_BEIR")
	}
	docs := beirRead(t, filepath.Join(dir, "corpus.jsonl"))
	qs := beirRead(t, filepath.Join(dir, "queries.jsonl"))
	f, e := os.Open(filepath.Join(dir, "qrels", "test.tsv"))
	require(t, e)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Scan()
	rels := map[string]map[string]int{}
	for s.Scan() {
		a := strings.Split(s.Text(), "\t")
		if len(a) != 3 {
			t.Fatal("bad qrel")
		}
		g, e := strconv.Atoi(a[2])
		require(t, e)
		if rels[a[0]] == nil {
			rels[a[0]] = map[string]int{}
		}
		rels[a[0]][a[1]] = g
	}
	require(t, s.Err())
	p := document.NewProcessor(document.DefaultConfig())
	idx := index.New()
	bv := suiteNewBleve(t, filepath.Join(t.TempDir(), "bleve"))
	defer bv.Close()
	batch := bv.NewBatch()
	var ids []string
	for _, d := range docs {
		processed, e := p.ProcessDocument(document.Document{Title: d.Title, Content: d.Title + " " + d.Text, Language: "en"})
		require(t, e)
		id := idx.AddDocument(processed)
		if int(id) != len(ids) {
			t.Fatal("id mismatch")
		}
		ids = append(ids, d.ID)
		require(t, batch.Index(d.ID, map[string]interface{}{"body": strings.Join(processed.Analysis.Tokens, " ")}))
		if batch.Size() >= 1000 {
			require(t, bv.Batch(batch))
			batch = bv.NewBatch()
		}
	}
	if batch.Size() > 0 {
		require(t, bv.Batch(batch))
	}
	r, e := retrieval.NewBM25Ranker(idx, retrieval.DefaultBM25Config())
	require(t, e)
	a, e := retrieval.NewAdaptiveRanker(r, retrieval.DefaultPlannerConfig())
	require(t, e)
	var sums [2][3]float64
	count := 0
	for _, q := range qs {
		judged, ok := rels[q.ID]
		if !ok {
			continue
		}
		terms := p.AnalyzeQuery(q.Text, "en")
		opts := makeOptions("or")
		opts.Limit = 100
		sg, e := a.Execute(terms, opts)
		require(t, e)
		bl, e := bv.Search(bleve.NewSearchRequestOptions(makeBleveQuery(terms, "or"), 100, 0, false))
		require(t, e)
		if !sg.TotalMatchesExact || uint64(sg.TotalMatches) != bl.Total {
			t.Fatalf("match mismatch %s", q.ID)
		}
		var x, y []string
		for _, h := range sg.Results {
			x = append(x, ids[h.DocID])
		}
		for _, h := range bl.Hits {
			y = append(y, h.ID)
		}
		for i, list := range [][]string{x, y} {
			n, m, rec := relevanceMetrics(list, judged)
			sums[i][0] += n
			sums[i][1] += m
			sums[i][2] += rec
			t.Logf("query=%s engine=%d ndcg10=%.6f mrr10=%.6f recall100=%.6f", q.ID, i, n, m, rec)
		}
		count++
	}
	if count == 0 || count != len(rels) {
		t.Fatalf("evaluated %d of %d", count, len(rels))
	}
	for i, engine := range []string{"SearchGO", "Bleve"} {
		t.Logf("engine=%s docs=%d queries=%d ndcg10=%.6f mrr10=%.6f recall100=%.6f", engine, len(docs), count, sums[i][0]/float64(count), sums[i][1]/float64(count), sums[i][2]/float64(count))
	}
}
