package comparison

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blevesearch/bleve/v2"
	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
)

type suiteWork struct {
	terms []string
	opts  retrieval.AdaptiveSearchOptions
	total uint64
	hits  int
}

func suiteWorkloads(t testing.TB, f *fixture) []suiteWork {
	t.Helper()
	var work []suiteWork
	for _, mode := range []string{"and", "or"} {
		for _, q := range queries {
			terms := f.processor.AnalyzeQuery(q, "en")
			opts := makeOptions(mode)
			a, e := f.searchgo.Execute(terms, opts)
			require(t, e)
			b, e := f.bleve.Search(bleve.NewSearchRequestOptions(makeBleveQuery(terms, mode), 10, 0, false))
			require(t, e)
			if !a.TotalMatchesExact || uint64(a.TotalMatches) != b.Total || len(a.Results) != len(b.Hits) {
				t.Fatalf("mismatch %s %s", mode, q)
			}
			work = append(work, suiteWork{terms, opts, b.Total, len(b.Hits)})
		}
	}
	return work
}

func suiteWorker(f *fixture, work []suiteWork, engine string) func(int) error {
	requests := make([]*bleve.SearchRequest, len(work))
	if engine == "Bleve" {
		for i, w := range work {
			requests[i] = bleve.NewSearchRequestOptions(makeBleveQuery(w.terms, w.opts.Mode), 10, 0, false)
		}
	}
	return func(i int) error {
		w := work[i]
		if engine == "SearchGO" {
			a, e := f.searchgo.Execute(w.terms, w.opts)
			if e != nil {
				return e
			}
			if !a.TotalMatchesExact || uint64(a.TotalMatches) != w.total || len(a.Results) != w.hits {
				return fmt.Errorf("SearchGO mismatch %d", i)
			}
		} else {
			a, e := f.bleve.Search(requests[i])
			if e != nil {
				return e
			}
			if a.Total != w.total || len(a.Hits) != w.hits {
				return fmt.Errorf("Bleve mismatch %d", i)
			}
		}
		return nil
	}
}

func BenchmarkWindowsParallel(b *testing.B) {
	f := buildFixture(b)
	work := suiteWorkloads(b, f)
	for _, m := range []int{1, 2, 4} {
		for _, engine := range []string{"SearchGO", "Bleve"} {
			b.Run(fmt.Sprintf("workers_x%d/%s", m, engine), func(b *testing.B) {
				n := runtime.GOMAXPROCS(0) * m
				workers := make([]func(int) error, n)
				for i := range workers {
					workers[i] = suiteWorker(f, work, engine)
				}
				var next atomic.Uint64
				var done atomic.Uint64
				b.ReportAllocs()
				b.ResetTimer()
				b.RunParallel(func(pb *testing.PB) {
					id := int(next.Add(1) - 1)
					run := workers[id]
					pos := id % len(work)
					var count uint64
					for pb.Next() {
						if e := run(pos); e != nil {
							b.Error(e)
							return
						}
						count++
						pos = (pos + 1) % len(work)
					}
					done.Add(count)
				})
				b.StopTimer()
				if done.Load() != uint64(b.N) {
					b.Fatalf("completed %d/%d", done.Load(), b.N)
				}
				b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "queries/sec")
			})
		}
	}
}

func TestWindowsLatency(t *testing.T) {
	f := buildFixture(t)
	work := suiteWorkloads(t, f)
	for _, n := range []int{1, 4, 12, 24, 48} {
		for round := 0; round < 3; round++ {
			engines := []string{"SearchGO", "Bleve"}
			if round%2 == 1 {
				engines[0], engines[1] = engines[1], engines[0]
			}
			for _, engine := range engines {
				const perWorker = 400
				samples := make([]time.Duration, n*perWorker)
				runs := make([]func(int) error, n)
				for i := range runs {
					runs[i] = suiteWorker(f, work, engine)
					for j := range work {
						require(t, runs[i](j))
					}
				}
				var wg sync.WaitGroup
				start := make(chan struct{})
				errs := make(chan error, n)
				wg.Add(n)
				for i := 0; i < n; i++ {
					go func(i int) {
						defer wg.Done()
						<-start
						for j := 0; j < perWorker; j++ {
							s := time.Now()
							e := runs[i]((i + j) % len(work))
							samples[i*perWorker+j] = time.Since(s)
							if e != nil {
								errs <- e
								return
							}
						}
					}(i)
				}
				begin := time.Now()
				close(start)
				wg.Wait()
				elapsed := time.Since(begin)
				close(errs)
				for e := range errs {
					require(t, e)
				}
				sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
				p := func(q int) float64 { return float64(samples[(len(samples)*q+99)/100-1]) / 1000 }
				t.Logf("engine=%s workers=%d round=%d requests=%d qps=%.2f p50_us=%.3f p95_us=%.3f p99_us=%.3f max_us=%.3f", engine, n, round+1, len(samples), float64(len(samples))/elapsed.Seconds(), p(50), p(95), p(99), p(100))
			}
		}
	}
}

func suiteNewBleve(t testing.TB, path string) bleve.Index {
	t.Helper()
	m := bleve.NewIndexMapping()
	m.ScoringModel = "bm25"
	require(t, m.AddCustomAnalyzer("shared_tokens", map[string]interface{}{"type": "custom", "tokenizer": "whitespace"}))
	fields := bleve.NewDocumentMapping()
	fields.Dynamic = false
	body := bleve.NewTextFieldMapping()
	body.Analyzer = "shared_tokens"
	body.Store = false
	body.IncludeTermVectors = false
	body.IncludeInAll = false
	body.DocValues = false
	fields.AddFieldMappingsAt("body", body)
	m.DefaultMapping = fields
	m.DefaultAnalyzer = "shared_tokens"
	require(t, m.Validate())
	bv, e := bleve.New(path, m)
	require(t, e)
	return bv
}

func suiteRead(t testing.TB, path string) []document.ProcessedDocument {
	t.Helper()
	file, e := os.Open(path)
	require(t, e)
	defer file.Close()
	s := bufio.NewScanner(file)
	s.Buffer(make([]byte, 65536), 16*1024*1024)
	p := document.NewProcessor(document.DefaultConfig())
	seen := map[[32]byte]bool{}
	var docs []document.ProcessedDocument
	for s.Scan() {
		var raw corpusDocument
		require(t, json.Unmarshal(s.Bytes(), &raw))
		d, e := p.ProcessDocument(document.Document{Title: raw.Title, Content: raw.Text, Language: raw.Language})
		require(t, e)
		if !seen[d.Document.Hash] {
			seen[d.Document.Hash] = true
			docs = append(docs, d)
		}
	}
	require(t, s.Err())
	if len(docs) != 60000 {
		t.Fatalf("expected 60000 got %d", len(docs))
	}
	return docs
}

func suiteBuild(t testing.TB, engine, path string, docs []document.ProcessedDocument) {
	t.Helper()
	if engine == "SearchGO" {
		idx := index.New()
		for _, d := range docs {
			idx.AddDocument(d)
		}
		require(t, persistence.SaveFile(idx, path, document.DefaultConfig(), persistence.FormatSGIDX))
		return
	}
	bv := suiteNewBleve(t, path)
	batch := bv.NewBatch()
	for i, d := range docs {
		require(t, batch.Index(strconv.Itoa(i), map[string]interface{}{"body": strings.Join(d.Analysis.Tokens, " ")}))
		if batch.Size() >= 1000 {
			require(t, bv.Batch(batch))
			batch = bv.NewBatch()
		}
	}
	if batch.Size() > 0 {
		require(t, bv.Batch(batch))
	}
	require(t, bv.Close())
}

func suiteSize(t testing.TB, path string) int64 {
	t.Helper()
	var size int64
	require(t, filepath.Walk(path, func(_ string, info os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	}))
	return size
}

func TestWindowsLifecycle(t *testing.T) {
	path := os.Getenv("SEARCH_BENCH_CORPUS")
	if path == "" {
		path = "../../../data/ag-news.jsonl"
	}
	docs := suiteRead(t, path)
	for round := 0; round < 5; round++ {
		engines := []string{"SearchGO", "Bleve"}
		if round%2 == 1 {
			engines[0], engines[1] = engines[1], engines[0]
		}
		for _, engine := range engines {
			p := filepath.Join(t.TempDir(), "index")
			runtime.GC()
			start := time.Now()
			suiteBuild(t, engine, p, docs)
			build := time.Since(start)
			size := suiteSize(t, p)
			start = time.Now()
			if engine == "SearchGO" {
				idx, _, e := persistence.LoadFile(p)
				require(t, e)
				r, e := retrieval.NewBM25Ranker(idx, retrieval.DefaultBM25Config())
				require(t, e)
				a, e := retrieval.NewAdaptiveRanker(r, retrieval.DefaultPlannerConfig())
				require(t, e)
				load := time.Since(start)
				if idx.DocumentCount() != len(docs) {
					t.Fatal("count")
				}
				t.Logf("engine=%s round=%d docs=%d build_ms=%.3f docs_sec=%.2f bytes=%d warm_open_ms=%.3f", engine, round+1, len(docs), float64(build)/1e6, float64(len(docs))/build.Seconds(), size, float64(load)/1e6)
				runtime.KeepAlive(a)
			} else {
				bv, e := bleve.Open(p)
				require(t, e)
				load := time.Since(start)
				count, e := bv.DocCount()
				require(t, e)
				if count != uint64(len(docs)) {
					t.Fatal("count")
				}
				t.Logf("engine=%s round=%d docs=%d build_ms=%.3f docs_sec=%.2f bytes=%d warm_open_ms=%.3f", engine, round+1, len(docs), float64(build)/1e6, float64(len(docs))/build.Seconds(), size, float64(load)/1e6)
				require(t, bv.Close())
			}
		}
	}
}
