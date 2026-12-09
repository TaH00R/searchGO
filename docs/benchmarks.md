# Benchmark ledger — Days 1–9

Historical Day 1–6 measurements on Intel Core i5-13420H, Windows amd64. Values are medians where three runs are available. See the [matched refactor measurements](refactor.md) for the current package layout.

| Metric | Value | Scope |
|---|---:|---|
| Day 1 crawl | 0.49 pages/s | Live, 100 stored |
| Day 2 crawler | 52,340 pages/s | Local fixture, 16 workers |
| Day 4 processing | 79,459 docs/s | Synthetic 50k existing documents |
| Day 5 index build | 1.55 s | 60k AG News |
| Index size | 17,063,207 B | GOB |
| End-to-end query | 690.568 µs | Warm benchmark |
| Parallel BM25 | 7,138 QPS | GOMAXPROCS=12 |
| Allocations/query | 101 | End-to-end |
| Bytes/query | 696,387 | Cumulative allocation, not RSS |
| Load | 157.58 ms | Index loading benchmark |

## Reproduce Day 5

```powershell
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkCorpusEndToEnd$' -benchmem -count=3
go test ./internal/index/codec/gob '-run=^$' '-bench=^BenchmarkCorpusIndexLoad$' -benchmem -count=3
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkCorpusRankerInitialization$' -benchmem -count=3
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkCorpusBM25Parallel$' -benchmem -count=3 '-benchtime=2s' '-cpu=1,4,8,12'
```

Use the same saved corpus and benchmark definitions. Preserve raw logs, commit ID, Go version, power mode and configuration. Parallel ns/op is inverse aggregate throughput, not individual latency. No external baseline or p95/p99 is established yet. Exact AG News provenance and licensing need confirmation.

## Day 6 — Retrieval optimization

| Metric | Value | Scope |
|---|---:|---|
| Warm end-to-end median | 86.755 µs | Five runs, query analysis + BM25 AND |
| Profiled warm run | 57.248 µs | Separate 5s benchmark |
| Query allocation | 536 B/op, 8 allocs/op | Warm end-to-end |
| Parallel exact count | 83,595 QPS | Median, GOMAXPROCS 12, six pre-analyzed OR queries |
| Parallel optional count | 126,564 QPS | Same parallel workload, pruning allowed |
| Peak optional-count throughput | 134,117 QPS | Single parallel run |
| Peak synthetic pruning | 99.58% | BlockMax-16, four-term OR, K=10 |
| Index coverage | 99.0% | Statement coverage |
| Block metadata init | 24.590 ms, 8,907,090 B/op | AG News, block size 16, median of three |

Detailed tables, profiles and constraints: [Day 6 progress](day-06/progress.md). The parallel Day 5 and Day 6 benchmarks are not directly comparable; warm AND before/after is the historical comparison. No external baseline or latency percentiles yet.

### Reproduce Day 6
```powershell
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkCorpusEndToEnd$' -benchmem -count=5
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkAdaptiveCorpus$' '-benchtime=300ms' -benchmem -count=3
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkAdaptiveParallel$' '-cpu=1,4,8,12' '-benchtime=1s' -benchmem -count=3
go test ./internal/retrieval '-run=^$' '-bench=^BenchmarkAdaptiveConstruction$' -benchmem -count=3
go test ./internal/retrieval '-coverprofile=coverage-retrieval.out' -count=1
go test ./internal/retrieval '-run=^$' '-fuzz=^FuzzRetrievalEquivalence$' '-fuzztime=60s'
go test -race ./... -count=1
go vet ./...
```

See [Day 7 storage benchmarks](day-07/benchmarks.md) and the [raw benchmark inventory](../benchmarks/README.md).

## Day 8 — Persistent engine and network benchmarks

74,038.31 successful HTTP RPS without errors at 100 clients and admission capacity 64; sustained 72,133.73 RPS for 120 seconds at 64 clients (P95 1.6812 ms, P99 2.5302 ms, zero errors). Localhost, eight repeated queries, shared hardware. See [full measurements and limitations](day-08/benchmarks.md).

## Day 9 — Browser and prefix retrieval

60,000 documents, 48,514 terms; 200 sequential warm localhost browser searches: mean 3.461 ms, P50 3.3 ms, P95 4.7 ms, P99 5.3 ms, max 6.6 ms, zero failures. All completed under 20 ms. Frequency-aware expansion restored top-ten overlap for `new yor` from 10% to 100% against `new york`. Ranked prefix median 1.239 µs; broad synthetic prefix 613.839 µs. See [methodology and limitations](day-09/benchmarks.md).


## Day 10 update — 9 December 2026

The Windows Bleve comparison is recorded in [Day 10 benchmarks](day-10/benchmarks.md). The original 60k latency milestone is met; release cleanup and other competitors remain pending. See [progress](day-10/progress.md), [limitations](day-10/limitations.md) and [next steps](day-10/next-steps.md). Earlier sections are historical records.


## Final benchmark extension

See [Linux competitive results](day-10/linux-benchmarks.md), [Wikipedia scalability](day-10/scalability.md) and [release limitations](day-10/limitations.md). These are historical measurements; final release validation remains pending.
