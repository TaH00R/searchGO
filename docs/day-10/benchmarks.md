# Day 10 — Windows comparison results

9 December 2026. Windows amd64, Intel Core i5-13420H, Go 1.27.1, Bleve v2.6.4. Base SearchGO commit `5eaa1a390fd4df514547037df7c37e939485ea66`; benchmark changes were uncommitted. AG News: 60,000 imported records, 19,493,949 bytes, SHA-256 `8b74f01b8497cc297908e9660de42c22b385a15d489816535e2205cb89421328`.

## Sequential retrieval

Median of five runs per engine/workload, 2-second benchmark duration. Exact counts, top 10, shared analyzed tokens. Geometric mean of per-workload median latency ratios: **10.28x**; excluding zero-match workloads: **9.29x**. All 20 workload medians favor SearchGO. 200 observations.

| Workload | SearchGO (µs) | Bleve (µs) | Ratio |
|---|---:|---:|---:|
| and/new_york | 104.835 | 549.478 | 5.24x |
| and/microsoft_windows | 13.515 | 225.057 | 16.65x |
| and/oil_prices | 22.819 | 222.611 | 9.76x |
| and/world_cup | 12.006 | 118.394 | 9.86x |
| and/computer | 6.547 | 70.224 | 10.73x |
| and/the | 184.459 | 2347.632 | 12.73x |
| and/international_technology_market | 7.322 | 47.908 | 6.54x |
| and/government_economic_policy | 3.083 | 33.369 | 10.82x |
| and/football_championship_results | 2.373 | 19.069 | 8.04x |
| and/zzznomatchzzz | 0.206 | 6.102 | 29.58x |
| or/new_york | 153.795 | 1643.327 | 10.69x |
| or/microsoft_windows | 40.231 | 390.737 | 9.71x |
| or/oil_prices | 64.629 | 619.272 | 9.58x |
| or/world_cup | 89.249 | 741.839 | 8.31x |
| or/computer | 17.311 | 129.170 | 7.46x |
| or/the | 180.989 | 2309.169 | 12.76x |
| or/international_technology_market | 57.940 | 372.673 | 6.43x |
| or/government_economic_policy | 31.436 | 260.940 | 8.30x |
| or/football_championship_results | 16.689 | 138.673 | 8.31x |
| or/zzznomatchzzz | 0.115 | 2.928 | 25.57x |

## Parallel retrieval

150 observations, 15 configurations, five repetitions. Geometric mean speedup 10.26x. QPS derived as 1e9 / median ns/op; ns/op is amortized throughput, not request latency.

| Configuration | GOMAXPROCS | SearchGO QPS | Bleve QPS | Ratio |
|---|---:|---:|---:|---:|
| workers_x1 | 1 | 22,088 | 2,206 | 10.01x |
| workers_x1 | 2 | 44,322 | 2,923 | 15.16x |
| workers_x1 | 4 | 85,099 | 8,904 | 9.56x |
| workers_x1 | 8 | 124,533 | 12,498 | 9.96x |
| workers_x1 | 12 | 140,726 | 13,044 | 10.79x |
| workers_x2 | 1 | 22,614 | 2,326 | 9.72x |
| workers_x2 | 2 | 45,306 | 4,598 | 9.85x |
| workers_x2 | 4 | 83,759 | 8,936 | 9.37x |
| workers_x2 | 8 | 123,138 | 11,748 | 10.48x |
| workers_x2 | 12 | 133,547 | 12,633 | 10.57x |
| workers_x4 | 1 | 21,821 | 2,259 | 9.66x |
| workers_x4 | 2 | 43,937 | 4,457 | 9.86x |
| workers_x4 | 4 | 81,813 | 8,654 | 9.45x |
| workers_x4 | 8 | 120,034 | 11,623 | 10.33x |
| workers_x4 | 12 | 129,803 | 12,826 | 10.12x |

## Lifecycle and memory

| Metric | SearchGO | Bleve |
|---|---:|---:|
| Prepared-document build (median) | 154.099 ms | 2104.198 ms |
| Build throughput | 389,359 docs/s | 28,514 docs/s |
| Persistent bytes | 7,608,119 | 15,128,115 |
| Warm open | 40.092 ms | 16.294 ms |
| Warm working set | 51.93 MiB | 21.18 MiB |
| Private commit | 88.82 MiB | 53.89 MiB |
| Live Go heap | 29.89 MiB | 0.56 MiB |

Five lifecycle rounds, three fresh memory processes per engine. SearchGO fully decodes the index; Bleve opens persistent structures. Build excludes common preprocessing. Working set is not allocation per query. No cold-cache claim.

## Corrected QPC latency

Median of five round percentiles, not pooled percentiles. All times in microseconds; QPS includes instrumentation.

| Workers | Engine | P50 | P95 | P99 | QPS | Worst observed (µs) |
|---:|---|---:|---:|---:|---:|---:|
| 1 | SearchGO | 32.4 | 190.7 | 459.4 | 17,297 | 1794.9 |
| 1 | Bleve | 220.5 | 2652.0 | 4683.3 | 1,785 | 6955.1 |
| 4 | SearchGO | 37.8 | 434.7 | 467.3 | 50,427 | 2979.4 |
| 4 | Bleve | 271.6 | 4323.7 | 5500.7 | 5,251 | 38850.1 |
| 12 | SearchGO | 40.9 | 480.2 | 598.2 | 113,368 | 10252.6 |
| 12 | Bleve | 382.4 | 5070.8 | 8240.0 | 11,732 | 57775.9 |
| 24 | SearchGO | 37.4 | 432.9 | 594.7 | 125,453 | 99237.5 |
| 24 | Bleve | 360.3 | 5754.3 | 30870.7 | 11,861 | 412324.0 |
| 48 | SearchGO | 41.2 | 488.6 | 835.7 | 119,312 | 123335.5 |
| 48 | Bleve | 396.0 | 28598.1 | 66780.3 | 11,964 | 374391.1 |

Total samples: 1,780,000. No zero-duration query samples. QPC frequency 10 MHz. Original latency.txt is superseded because its timer yielded zero medians. Closed-loop local retrieval only, not HTTP or open-loop arrivals.

## Evidence

Raw logs: `windows-20261209-165817.zip` (sequential, parallel, lifecycle, memory, correctness, ranking, relevance) and `windows-fixes-20261209-171715.zip` (clock, scoring, QPC latency, environment). See [relevance](relevance.md), [reproduction](reproduction.md), and [limitations](limitations.md).
