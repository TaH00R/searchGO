# Day 9 benchmarks

Hardware: Intel Core i5-13420H, Windows amd64. Corpus: 60,000 AG News documents, 48,514 indexed terms. Go benchmark suffix `-12` indicates GOMAXPROCS 12. Values below are medians of three runs unless stated otherwise.

## Vocabulary

| Operation | Initial ns/op | Frequency-aware ns/op | Final B/op | Final allocs/op |
|---|---:|---:|---:|---:|
| Prefix 1k | 108.1 | 115.3 | 160 | 1 |
| Prefix 50k | 210.9 | 166.6 | 160 | 1 |
| Prefix 100k | 206.8 | 170.9 | 160 | 1 |
| Prefix 1M | 129.6 | 200.1 | 160 | 1 |
| Contains | 45.18 | 86.64 | 0 | 0 |
| Parallel prefix | 58.38 | 70.62 | 160 | 1 |
| Ranked prefix | — | 1239 | 192 | 1 |
| Relevant prefix | — | 1283 | 320 | 2 |
| Broad prefix | — | 613839 | 320 | 2 |

Synthetic repeated-prefix workloads; ranked benchmark scans roughly 100 matching terms, broad benchmark scans 50k. Synthetic fixtures have zero document frequencies, so they do not reproduce real frequency distributions. Parallel ns/op is inverse aggregate throughput, not per-request latency. Do not infer vocabulary size scaling from the nonmonotonic measurements.

```powershell
go test ./internal/query -run '^$' -bench 'BenchmarkVocabulary' -benchmem -count=3
```

## Relevance smoke test

| Metric | Alphabetical expansion | Frequency-aware expansion |
|---|---:|---:|
| `new yor` alternatives | 8 | 1 |
| Matches | 3118 | 3109 |
| Overlap with exact `new york` top ten | 1/10 | 10/10 |
| Observed engine time | 1.0244 ms (one detailed response) | 0.5047 ms |

Exact `new york` had 3,109 matches. Final prefix results matched its order and scores. These are single-query measurements, not controlled latency comparisons or judged relevance metrics.

## Browser workload

| Metric | Observed ms |
|---|---:|
| Min | 2.5 |
| Mean | 3.461 |
| P50 | 3.3 |
| P90 | 4.3 |
| P95 | 4.7 |
| P99 | 5.3 |
| Max | 6.6 |

200/200 completed; zero failures; 200/200 under 20 ms. P99 is 73.5% below the 20 ms target. The original document-count target of 50k was exceeded by 20%.

Workload: `new york`, `new yor`, `technology`, `microsoft`, `micros`, `oil prices`, `stock market`, `football`, `bank`, `technol`. Twenty warmup submissions followed by 200 sequential measured submissions using the real form and a PerformanceObserver for `searchgo:query-to-dom`; nearest-rank percentiles. Localhost; warm repeated queries, not concurrent clients. The timing includes fetch, JSON processing and DOM updates through the performance measurement; it does not establish paint or remote latency. Browser version, revision, power mode and complete selected control settings were not recorded. Repeat on final release UI and retain raw samples. No external comparative claim.

## Startup

Latest autocomplete backend server log: index load 12.7209 ms, initialization 27.987 ms; combined 40.7079 ms. These are single startup observations. Admission 128, timeout 250 ms, reload disabled. Zero-valued individual Go timings observed earlier are not evidence of zero execution cost; timer resolution or measurement granularity may contribute.

## Evidence

User terminal logs dated 2026-12-08, uploaded `Pasted text(20261208-154344).txt` (updated vocabulary and regression logs), browser console screenshot and reported live API responses. Final suggestion concurrency benchmark and final full race run are not yet supplied.
