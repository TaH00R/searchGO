# Benchmark ledger — Days 1–5

Hardware: Intel Core i5-13420H, Windows amd64. Reported measurements, not rerun for this documentation. Medians where three runs are available.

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
go test ./internal/index '-run=^$' '-bench=^BenchmarkCorpusEndToEnd$' -benchmem -count=3
go test ./internal/index '-run=^$' '-bench=^BenchmarkCorpus(IndexLoad|RankerInitialization)$' -benchmem -count=3
go test ./internal/index '-run=^$' '-bench=^BenchmarkCorpusBM25Parallel$' -benchmem -count=3 '-benchtime=2s' '-cpu=1,4,8,12'
```

Use the same saved corpus and benchmark definitions. Preserve raw logs, commit ID, Go version, power mode and configuration. Parallel ns/op is inverse aggregate throughput, not individual latency. No external baseline or p95/p99 is established yet. Exact AG News provenance and licensing need confirmation.
