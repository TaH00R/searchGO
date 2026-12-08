# Day 8 — Benchmark report

## Environment and methodology
Windows amd64, Intel Core i5-13420H (12 logical processors), 60,000 AG News documents, 48,514 terms, local SGIDX snapshot. Network tests used eight repeated queries (`new york`, `market`, `stock market`, `united states`, `technology`, `world news`, `oil prices`, `new york market technology`), K=10, HTTP keep-alive and shared client/server hardware. Default AND BM25 exact count; strategy experiments use OR BM25 with exact count not required. One run per network configuration; 15s measurement and 3s warmup except sustained run (120s/5s). Throughput counts completed HTTP 200 responses with full body transfer. Latencies include TCP/HTTP transfer, not only ranking. No JSON correctness verification per request. Raw logs remain the primary evidence.

## Full network results

| Run | Clients | Successful | RPS | P50 | P95 | P99 | P99.9 | Error rate | 503 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| sweep-1 | 1 | 130400 | 8693.10 | 0.0000 ms | 0.5184 ms | 0.5580 ms | 0.9494 ms | 0.0000% | 0 |
| sweep-2 | 2 | 260437 | 17362.36 | 0.0000 ms | 0.5276 ms | 0.5692 ms | 0.6690 ms | 0.0000% | 0 |
| sweep-4 | 4 | 411726 | 27447.84 | 0.0000 ms | 0.5328 ms | 0.5778 ms | 1.0105 ms | 0.0000% | 0 |
| sweep-8 | 8 | 702211 | 46813.09 | 0.0000 ms | 0.5512 ms | 1.0014 ms | 1.5068 ms | 0.0000% | 0 |
| sweep-12 | 12 | 872667 | 58177.30 | 0.0000 ms | 0.5968 ms | 0.7208 ms | 1.2324 ms | 0.0000% | 0 |
| sweep-16 | 16 | 834202 | 55611.39 | 0.0000 ms | 0.7307 ms | 1.1266 ms | 1.6907 ms | 0.0000% | 0 |
| sweep-32 | 32 | 939787 | 62651.16 | 0.5376 ms | 1.2065 ms | 1.7965 ms | 2.8597 ms | 0.0000% | 0 |
| sweep-64 | 64 | 1027473 | 68496.87 | 0.9511 ms | 1.9313 ms | 2.7667 ms | 4.7473 ms | 0.0000% | 0 |
| sweep-100 | 100 | 1059249 | 70610.96 | 1.3199 ms | 2.7121 ms | 4.0022 ms | 7.4177 ms | 0.0000% | 0 |
| sweep-128 | 128 | 1074220 | 71607.00 | 1.7055 ms | 3.3978 ms | 5.0889 ms | 9.4530 ms | 0.0000% | 0 |
| sweep-256 | 256 | 1074446 | 71627.09 | 3.2936 ms | 7.2363 ms | 14.7916 ms | 24.2675 ms | 0.0000% | 0 |
| sustained-64 | 64 | 8656109 | 72133.73 | 0.9213 ms | 1.6812 ms | 2.5302 ms | 5.1269 ms | 0.0000% | 0 |
| strategy-auto | 64 | 721781 | 48115.78 | 1.2171 ms | 2.7924 ms | 4.0627 ms | 7.5071 ms | 0.0000% | 0 |
| strategy-daat | 64 | 834878 | 55654.28 | 1.0476 ms | 2.3473 ms | 3.3954 ms | 5.8989 ms | 0.0000% | 0 |
| strategy-maxscore | 64 | 760429 | 50691.59 | 1.1730 ms | 2.5276 ms | 3.6451 ms | 7.1277 ms | 0.0000% | 0 |
| strategy-wand | 64 | 513752 | 34249.86 | 1.6230 ms | 3.9499 ms | 6.4693 ms | 16.2246 ms | 0.0000% | 0 |
| strategy-blockmax | 64 | 523243 | 34880.02 | 1.7388 ms | 3.5869 ms | 5.0912 ms | 9.7513 ms | 0.0000% | 0 |
| rank-bm25 | 64 | 1010464 | 67362.96 | 0.9420 ms | 2.0750 ms | 3.2189 ms | 6.0280 ms | 0.0000% | 0 |
| rank-tfidf | 64 | 238831 | 15918.28 | 3.0423 ms | 11.0835 ms | 20.0486 ms | 30.1925 ms | 0.0000% | 0 |
| rank-boolean | 64 | 819262 | 54614.08 | 1.0398 ms | 2.6991 ms | 4.2352 ms | 7.4073 ms | 0.0000% | 0 |
| capacity-8 | 100 | 848374 | 56554.88 | 1.3827 ms | 3.0967 ms | 4.4634 ms | 7.0085 ms | 15.8324% | 159584 |
| capacity-12 | 100 | 1118508 | 74563.12 | 1.2442 ms | 2.5757 ms | 3.7792 ms | 6.8445 ms | 0.1738% | 1947 |
| capacity-16 | 100 | 1082004 | 72129.86 | 1.3121 ms | 2.6226 ms | 3.7972 ms | 6.8274 ms | 0.0176% | 190 |
| capacity-32 | 100 | 1080883 | 72055.60 | 1.3139 ms | 2.6146 ms | 3.8057 ms | 6.6313 ms | 0.0027% | 29 |
| capacity-64 | 100 | 1110615 | 74038.31 | 1.2650 ms | 2.5615 ms | 3.7273 ms | 6.6675 ms | 0.0000% | 0 |
| capacity-128 | 100 | 1019919 | 67990.61 | 1.3383 ms | 3.0025 ms | 4.5536 ms | 8.5650 ms | 0.0000% | 0 |
| capacity-256 | 100 | 872354 | 58155.97 | 1.5193 ms | 3.6053 ms | 5.9586 ms | 11.5549 ms | 0.0000% | 0 |

Zero P50 samples in low-concurrency runs are clock/instrumentation artifacts or unresolved timing issues, not physically zero latency. All runs recorded zero client and server timeouts and zero transport errors; capacity 8/12/16/32 returned 503. The original sweep recorded 9,921,984 admitted and completed handlers (including warmup/preflight), active 0, peak 125, rejected 0, cancelled 0.

## Key findings
- Sustained: 8,656,109 successful searches, 72,133.73 RPS, P95 1.6812 ms, P99 2.5302 ms, P99.9 5.1269 ms, maximum 125.8547 ms, 11,144.65 MB response data, no failures.
- Best error-free throughput: 74,038.31 RPS at 100 clients, capacity 64, P95 2.5615 ms and P99 3.7273 ms. Peak successful throughput 74,563.12 RPS at capacity 12 included 1,947 rejections (0.1738%).
- DAAT led the OR strategy experiment (55,654.28 RPS); auto 48,115.78 RPS, MaxScore 50,691.59, WAND 34,249.86, BlockMax 34,880.02. This is workload-specific, not universal algorithm superiority.
- BM25 67,362.96 RPS vs Boolean 54,614.08 and TF-IDF 15,918.28 under AND; implementation paths differ.

## In-process and optimization measurements
| Metric | Result | Interpretation |
|---|---|---|
| Adaptive initialization baseline | 19.543 ms, 8,907,080 B/op, 48,791 allocs/op | Median |
| Arena + finite validation | 22.373 ms, 5,696,192 B/op, 133 allocs/op | 99.73% fewer allocations, 36.05% fewer bytes; not faster initialization |
| Persistent engine peak | 187,262 QPS | Parallel in-process workload |
| HTTP handler peak | 169,899 RPS | In-process recorder, no TCP |
| HTTP handler median exact/nonexact | 160,142 / 159,562 RPS | After deadlines; 31 allocs/op, ~5,835 B/op |
| Timeout context creation | 368 ns/op, 272 B/op, 4 allocs/op | Median of five |
| DAAT context engine | 98.785 µs, 1,016 B/op, 9 allocs/op | Median; not a percentile |
| Pruned context median overhead | MaxScore -1.05%, WAND +2.47%, BlockMax +0.83% | Background vs cancellable; equal allocation counts |

### Reference optimization (median)
| Mode | Initial cancellable µs | Merge implementation µs | Initial B/op | Final B/op |
|---|---:|---:|---:|---:|
| BM25 AND | 1399.339 | 1062.931 | 1224576 | 633040 |
| BM25 OR | 559.952 | 487.723 | 592080 | 592080 |
| TF-IDF AND | 1324.090 | 514.408 | 1224576 | 633040 |
| TF-IDF OR | 1298.602 | 532.738 | 592080 | 592080 |
| Boolean AND | 1426.928 | 57.102 | 632656 | 41120 |
| Boolean OR | 1154.995 | 62.896 | 632656 | 90272 |

OR scoring paths were unchanged by merge optimization; timing differences may be run variation. Boolean AND/OR memory and latency improvement is consistent with removing the hash map and sort.

## Acceptance and limits
10k RPS and 100 concurrent clients achieved. At 64 clients sustained P95/P99 targets (<2/<5 ms) achieved; at 100 clients P95 missed, P99 met with capacity 64. Warm query <20ms achieved in tested workloads, but reliable P50 <100µs not established. Initialization <5ms missed. The peak handler and engine figures are different workloads/layers and cannot be directly interpreted as overhead ratios. No external engine baseline. Closed-loop measurements can exhibit coordinated omission; success-only percentiles omit failed responses. One run per network configuration cannot establish statistical significance. Thermal/GC effects not isolated; exact latency samples require O(N) memory. Record Go version, commit, power settings, dataset checksum and CPU profile in future repetitions. See [runbook](operations.md).
