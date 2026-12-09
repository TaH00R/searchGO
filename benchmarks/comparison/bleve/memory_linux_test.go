package comparison

import (
	"github.com/blevesearch/bleve/v2"
	"os"
	"path/filepath"
	"runtime"
	"search-engine/internal/document"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
	"strings"
	"testing"
)

func memorySampleLinux(t *testing.T, phase string) {
	t.Helper()
	runtime.GC()
	raw, err := os.ReadFile("/proc/self/smaps_rollup")
	require(t, err)
	var g runtime.MemStats
	runtime.ReadMemStats(&g)
	t.Logf("phase=%s go_heap_alloc_bytes=%d", phase, g.HeapAlloc)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "Rss:") || strings.HasPrefix(line, "Pss:") || strings.HasPrefix(line, "Private_Clean:") || strings.HasPrefix(line, "Private_Dirty:") {
			t.Logf("phase=%s %s", phase, line)
		}
	}
}
func TestLinuxMemoryBuild(t *testing.T) {
	engine := os.Getenv("SEARCH_BENCH_ENGINE")
	if engine == "" {
		t.Skip("runner only")
	}
	path := os.Getenv("SEARCH_BENCH_CORPUS")
	docs := suiteRead(t, path)
	suiteBuild(t, engine, filepath.Join(os.Getenv("SEARCH_BENCH_MEMORY_DIR"), engine), docs)
}
func TestLinuxMemory(t *testing.T) {
	engine := os.Getenv("SEARCH_BENCH_ENGINE")
	if engine == "" {
		t.Skip("runner only")
	}
	path := filepath.Join(os.Getenv("SEARCH_BENCH_MEMORY_DIR"), engine)
	memorySampleLinux(t, "baseline")
	p := document.NewProcessor(document.DefaultConfig())
	if engine == "SearchGO" {
		idx, _, e := persistence.LoadFile(path)
		require(t, e)
		r, e := retrieval.NewBM25Ranker(idx, retrieval.DefaultBM25Config())
		require(t, e)
		a, e := retrieval.NewAdaptiveRanker(r, retrieval.DefaultPlannerConfig())
		require(t, e)
		memorySampleLinux(t, "opened")
		for i := 0; i < 20; i++ {
			for _, q := range queries {
				_, e := a.Execute(p.AnalyzeQuery(q, "en"), makeOptions("or"))
				require(t, e)
			}
		}
		memorySampleLinux(t, "warmed")
		runtime.KeepAlive(a)
	} else {
		bv, e := bleve.Open(path)
		require(t, e)
		defer bv.Close()
		memorySampleLinux(t, "opened")
		for i := 0; i < 20; i++ {
			for _, q := range queries {
				_, e := bv.Search(bleve.NewSearchRequestOptions(makeBleveQuery(p.AnalyzeQuery(q, "en"), "or"), 10, 0, false))
				require(t, e)
			}
		}
		memorySampleLinux(t, "warmed")
		runtime.KeepAlive(bv)
	}
}
