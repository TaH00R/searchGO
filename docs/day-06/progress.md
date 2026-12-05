# Day 6 — High-performance adaptive retrieval

**5 December 2026 | Completed implementation and verification**

## Objective and baseline
Preserve standard BM25 and deterministic ranking while eliminating query-scale score maps and intermediate posting-ID arrays. The Day 5 AG News index contains 60,000 imported documents, 48,514 terms and 1,973,542 postings. The baseline warm end-to-end median was 690.568 µs, 696,387 B/op and 101 allocs/op. This is not a 60k live-crawl benchmark.

## Implementation sequence
1. Preserved `ExecuteReference` as an exhaustive TAAT correctness oracle. Existing `Execute` keeps exact match counts.
2. Added `PostingIterator` with monotonic galloping advancement and binary search inside the bracket. Iterator fuzzing reported 5,105,358 executions; near seeks favored galloping, far seeks favored binary search in microbenchmarks. A hybrid is future work.
3. Implemented conjunctive DAAT, driven by the shortest posting list, scoring only intersecting documents in original query-term order.
4. Implemented disjunctive DAAT, traversing the union without a score map. Both paths use a bounded top-K heap and count matches exactly.
5. Added MaxScore using theoretical nonnegative term bounds, essential/nonessential partitioning and candidate rejection. Strictly below-threshold pruning preserves ties.
6. Added WAND using doc-ID-ordered cursors and safe pivot bounds accumulated in original term order. Single active term falls back to DAAT.
7. Added a conservative block-max WAND variant, with per-term posting blocks and actual maximum BM25 contributions. Metadata is constructed in memory, leaving GOB unchanged; immutable index and scoring configuration are required.
8. Added `AdaptiveRanker` with configurable heuristics based on active terms, document frequency, density, postings and K. Exact counts default to true; pruned OR retrieval is opt-in. Manual strategies available. Unknown counts use -1 plus `TotalMatchesExact=false`, not number scored.
9. Added edge tests, differential fuzzing and CLI flags `-strategy`, `-exact-count`, `-block-size`.

## Final measured outcomes
| Metric | Day 5 | Day 6 |
|---|---:|---:|
| Warm end-to-end median | 690.568 µs | 86.755 µs |
| Bytes/op | 696,387 | 536 |
| Allocations/op | 101 | 8 |
| Index statement coverage | 98.4% | 99.0% |
| Parallel throughput (different workloads) | 7,138 QPS | 126,564 QPS optional count; 83,595 exact |

Five final warm runs: 59.684, 93.822, 90.582, 86.755, 83.572 µs. Median speedup 7.96×, allocation reduction 99.923%. Separate 5-second profiled run: 57.248 µs/op, 17,468 QPS, 536 B/op, 8 allocs/op. The timed end-to-end benchmark is query analysis plus warm BM25 AND execution, not CLI startup or HTTP latency.

## Adaptive synthetic benchmark
Medians of three runs, µs/op, 60k synthetic documents, four-term vocabulary, K=10. All strategies were checked against reference results. DAAT additionally counts matches; dynamic pruning need not. Same-strategy auto/forced differences reflect benchmark noise.

| Query | DAAT | MaxScore | WAND | BlockMax | Auto | Selected |
|---|---:|---:|---:|---:|---:|---|
| SingleCommon | 178.304 | 401.712 | 364.308 | 109.254 | 78.777 | blockmax |
| SingleRare | 6.973 | 12.240 | 4.127 | 7.773 | 3.987 | daat |
| CommonFrequent | 846.750 | 825.005 | 1239.912 | 400.916 | 250.204 | blockmax |
| CommonRare | 228.024 | 58.431 | 75.000 | 169.544 | 48.131 | wand |
| ThreeTerms | 730.915 | 293.475 | 666.383 | 767.898 | 378.042 | maxscore |
| FourTerms | 808.064 | 72.181 | 163.603 | 577.200 | 105.395 | maxscore |
| MediumRare | 70.641 | 22.920 | 44.535 | 81.249 | 27.797 | maxscore |
| FrequentRare | 229.650 | 38.212 | 61.860 | 123.923 | 32.579 | maxscore |
| Missing | 0.142 | 0.163 | 0.146 | 0.185 | 0.149 | daat |

Peak synthetic pruning: MaxScore 98.65% (726/53,619 scored), WAND 99.54% (244/53,619), BlockMax-16 99.58% (223/53,619). Higher pruning does not imply lower latency. BMW block sizes 16–256 tested; no universal winner; 16 selected provisionally.

## Real-corpus benchmark
Medians of three runs, µs/op, AG News 60k, pre-analyzed terms, K=10, OR retrieval. All auto medians below 100 µs for this small query sample.

| Query | DAAT | MaxScore | WAND | BlockMax | Auto | Selected |
|---|---:|---:|---:|---:|---:|---|
| new york | 89.424 | 76.623 | 180.083 | 95.261 | 92.555 | daat |
| microsoft windows | 31.848 | 27.224 | 49.471 | 63.890 | 29.563 | daat |
| oil prices | 47.240 | 35.381 | 50.612 | 31.135 | 28.149 | daat |
| world cup | 32.887 | 23.141 | 40.848 | 50.174 | 32.998 | daat |
| computer | 6.406 | 12.092 | 6.501 | 8.943 | 6.441 | daat |
| the | 177.036 | 378.829 | 176.654 | 60.487 | 60.587 | blockmax |
| international technology market | 58.342 | 76.804 | 100.191 | 164.634 | 87.054 | daat |
| government economic policy | 34.947 | 27.585 | 45.763 | 67.678 | 30.313 | daat |
| football championship results | 17.036 | 31.598 | 38.249 | 51.632 | 16.910 | daat |
| zzznomatchzzz | 0.110 | 0.120 | 0.116 | 0.128 | 0.118 | daat |

Auto selects DAAT for nine of ten queries; MaxScore wins some forced comparisons. Avoid overfitting heuristics to these examples. No held-out query workload or relevance judgments yet.

## Parallel benchmark
Median QPS across three runs, six pre-analyzed queries, GOMAXPROCS varied. Optional count allows pruning but some queries still use exact DAAT.

| GOMAXPROCS | Exact count | Optional count |
|---:|---:|---:|
| 1 | 8,935 | 22,944 |
| 4 | 36,818 | 83,265 |
| 8 | 62,876 | 100,607 |
| 12 | 83,595 | 126,564 |

Peak optional-count run 134,117 QPS. Exact-count allocation 477 B/op; optional 481 B/op; both 6 allocs/op. Parallel ns/op measures inverse aggregate throughput, not request latency.

## Metadata cost (AG News)
| Block size | Blocks | Median construction ms | Median allocated bytes |
|---:|---:|---:|---:|
|16|158,918|24.590|8,907,090|
|32|100,832|32.743|7,929,592|
|64|72,702|29.472|7,464,376|
|128|59,351|27.382|7,244,344|

48,791 allocations per construction in each configuration. Allocated bytes are not retained RAM. Metadata built eagerly even for one-shot exhaustive CLI queries.

## Verification
- All reported index unit tests, randomized comparisons (50,000 across five optimized paths, plus planner checks), concurrent comparisons, full repository race tests and go vet passed.
- Statement coverage recovered from 96.4% to 99.0%. Iterator, DAAT, heap and planner selection reached 100% statement coverage.
- Retrieval fuzz: 1,135,307 executions in 61 seconds, 143 new interesting inputs, no detected mismatch. Combined iterator + retrieval fuzz executions: 6,240,665. Fuzz inputs may be skipped and testing is not a proof.
- CLI rebuilt after stale executable lacked strategy flag. `new york` auto DAAT returned 9,079 matches, 10 results; forced MaxScore scored 3,176, same displayed scores and ordered IDs (65.02% evaluations avoided). `the` auto blockmax scored 912 of 48,661 postings (98.13% avoided). Pruned responses do not claim exact total hit counts. CLI reported zero-duration query timing; use benchmark measurements instead.

## Final profiles
CPU flat shares: scorePosting 34.69%, Advance 22.74%, executeANDDAAT 16.76%, heap Offer 6.12%. executeANDDAAT cumulative 90.82%; cumulative shares overlap. Original score-map and posting-ID allocation hotspots absent from reported top nodes. Profiled allocation traffic: 369.35 MB total; Load 308.41 MB (83.50%), Execute 49.51 MB (13.40%). Includes repeated benchmark initialization outside the timed loop, not RSS or per-query memory. Gob Decode cumulative 76.70%. Heap result copying/sorting and iterator preparation remain small query allocations.

## Decisions and limitations
Keep standard BM25; no relevance formula changes today. BlockMax is a conservative variant rather than a tuned reproduction of the original BMW algorithm. Exact count is default. Current planner uses empirical rules, not a learned model. Index loading and metadata construction remain eager. Future priorities: binary format, hybrid seeks, scoring layout, held-out workload and external comparisons. No claim of outperforming Lucene, Tantivy or Bleve yet. No HTTP service or browser UI yet.

## Evidence
User-supplied Day 6 test and benchmark logs (5 December 2026), including `day6-adaptive-*`, `day6-final-coverage.txt`, `day6-final-end-to-end.txt`, CPU and memory profile summaries. Hardware Windows amd64, Intel Core i5-13420H. Documentation transcribes measurements; no fresh execution or current-source audit. Earlier Day 1–5 journals retained from archive.

[Study notes](study.md) · [Benchmark ledger](../benchmarks.md) · [Roadmap](../roadmap.md)
