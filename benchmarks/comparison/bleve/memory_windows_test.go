package comparison

import (
	"github.com/blevesearch/bleve/v2"
	"os"
	"path/filepath"
	"runtime"
	"search-engine/internal/document"
	"search-engine/internal/persistence"
	"search-engine/internal/retrieval"
	"syscall"
	"testing"
	"unsafe"
)

type winMemory struct {
	CB                                                                                                                        uint32
	Faults                                                                                                                    uint32
	PeakWorkingSet, WorkingSet, QuotaPeakPaged, QuotaPaged, QuotaPeakNonPaged, QuotaNonPaged, Pagefile, PeakPagefile, Private uintptr
}

func memorySample(t *testing.T, phase string) {
	t.Helper()
	runtime.GC()
	var m winMemory
	m.CB = uint32(unsafe.Sizeof(m))
	p := syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	ok, _, e := p.Call(^uintptr(0), uintptr(unsafe.Pointer(&m)), uintptr(m.CB))
	if ok == 0 {
		t.Fatal(e)
	}
	var g runtime.MemStats
	runtime.ReadMemStats(&g)
	t.Logf("phase=%s working_set_bytes=%d private_commit_bytes=%d process_peak_working_set_bytes=%d go_heap_alloc_bytes=%d", phase, m.WorkingSet, m.Private, m.PeakWorkingSet, g.HeapAlloc)
}
func TestWindowsMemoryBuild(t *testing.T) {
	engine := os.Getenv("SEARCH_BENCH_ENGINE")
	if engine == "" {
		t.Skip("runner only")
	}
	path := os.Getenv("SEARCH_BENCH_CORPUS")
	docs := suiteRead(t, path)
	suiteBuild(t, engine, filepath.Join(os.Getenv("SEARCH_BENCH_MEMORY_DIR"), engine), docs)
}
func TestWindowsMemory(t *testing.T) {
	engine := os.Getenv("SEARCH_BENCH_ENGINE")
	if engine == "" {
		t.Skip("runner only")
	}
	path := filepath.Join(os.Getenv("SEARCH_BENCH_MEMORY_DIR"), engine)
	memorySample(t, "baseline")
	p := document.NewProcessor(document.DefaultConfig())
	if engine == "SearchGO" {
		idx, _, e := persistence.LoadFile(path)
		require(t, e)
		r, e := retrieval.NewBM25Ranker(idx, retrieval.DefaultBM25Config())
		require(t, e)
		a, e := retrieval.NewAdaptiveRanker(r, retrieval.DefaultPlannerConfig())
		require(t, e)
		memorySample(t, "opened")
		for i := 0; i < 20; i++ {
			for _, q := range queries {
				_, e := a.Execute(p.AnalyzeQuery(q, "en"), makeOptions("or"))
				require(t, e)
			}
		}
		memorySample(t, "warmed")
		runtime.KeepAlive(a)
	} else {
		bv, e := bleve.Open(path)
		require(t, e)
		defer bv.Close()
		memorySample(t, "opened")
		for i := 0; i < 20; i++ {
			for _, q := range queries {
				_, e := bv.Search(bleve.NewSearchRequestOptions(makeBleveQuery(p.AnalyzeQuery(q, "en"), "or"), 10, 0, false))
				require(t, e)
			}
		}
		memorySample(t, "warmed")
		runtime.KeepAlive(bv)
	}
}
