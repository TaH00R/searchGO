# Day 2 — Concurrent crawling

## Implementation
Replaced sequential work with concurrent workers, synchronized frontier and storage, per-origin pacing and shared robots caching. Cancellation, multiple seeds, live statistics and bounded work became important as independent origins progressed concurrently. A per-origin gate prevents workers from simultaneously bypassing the same pacing state.

## Verification
Concurrent frontier, fetcher, robots and storage tests passed. Robots pacing test: eight permits in about 203.6 ms. Storage test: 32 workers × 100 unique saves; duplicate contention stored one document. Fetcher tests included cancellation, timeout, redirect, body limits and invalid content types.

| Workers | Local fixture throughput (pages/s) |
|---:|---:|
| 1 | 10,103 |
| 8 | 41,870 |
| 16 | 52,340 |
| 32 | 50,502 |

These are local 2,048-page benchmark workloads, not internet crawl rates. Sixteen workers gave about 5.18× the single-worker throughput; 32 did not improve it.

## Blog angle
Concurrency is about ownership and coordination, not simply spawning goroutines. Explain why origin-specific pacing is necessary and why throughput eventually plateaus.

## Evidence note
Reconstructed from project conversations and developer-reported test/benchmark logs. Hardware for reported local benchmarks: Windows amd64, Intel Core i5-13420H.

[Study notes](study.md) · [Roadmap](../roadmap.md)
