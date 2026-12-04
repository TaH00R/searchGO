# Day 5 — Inverted index and ranked retrieval

## Implementation
Built a persistent GOB inverted index, corpus builder, Boolean AND/OR, term and corpus statistics, TF-IDF, BM25, deterministic top-K ranking and a ranked CLI. Ranking work advanced ahead of the intended schedule. A 100-document save/reload smoke test preceded the larger AG News experiment.

## Real corpus results
60,000/60,000 AG News documents indexed, no duplicate or empty skips. Build 1.55 s (~38,710 docs/s), index 17,063,207 bytes (16.27 MiB). Vocabulary 48,514; tokens 2,395,625; postings 1,973,542; average length 39.93. `new york` AND matched 3,109; nonsense query matched zero. These documents were imported, not live-crawled.

## Ranking verification
Index coverage progressed from 94.0% to 95.7% with TF-IDF and 97.1% with BM25; later checkpoint reported 98.4%. Tests included score reference equivalence, frequency saturation, length normalization, repeated terms, deterministic results and concurrent BM25. Race tests passed for the index package. Final repository-wide Day 5 verification is not recorded here.

| Benchmark (median of three) | Result |
|---|---:|
| End-to-end query | 690.568 µs |
| Allocated bytes/query | 696,387 |
| Allocations/query | 101 |
| Index load | 157.58 ms |
| Ranker initialization | 303.182 µs |
| Parallel BM25, GOMAXPROCS 1/4/8/12 | 1,535 / 4,292 / 6,193 / 7,138 QPS |

## Profiling and next steps
Profiled query: 438.404 µs, 696,384 B/op. Score accumulation consumed 63.59% cumulative sampled CPU and 84.23% allocated bytes; map assignment 58.26% cumulative CPU. Posting ID extraction and intersection added 7.60% and 7.09% of allocated bytes. Together the three allocation hotspots account for 98.92%. Cumulative allocations 37.64 GB across profiling, not resident RAM. Heap insertion only 0.93% cumulative CPU. Prioritize direct posting traversal and DAAT ranking rather than rewriting the heap.

## Blog angle
From Boolean matching to ranked search: show why raw term counts are insufficient, how BM25 saturates frequency and normalizes length, and how profiling exposes architectural overhead. No comparative superiority claim is established yet.

## Evidence note
Reconstructed from project conversations and developer-reported test/benchmark logs. Hardware for reported local benchmarks: Windows amd64, Intel Core i5-13420H.

[Study notes](study.md) · [Roadmap](../roadmap.md)
