# Day 8 — Persistent search service and operational hardening

**Date:** December 8, 2026 · **Status:** Engineering complete; some performance targets remain open.

## Objective
Move index loading and retrieval initialization out of the query path, expose a concurrent HTTP service, and measure actual local TCP/HTTP performance on the 60,000-document AG News corpus (48,514 terms). Platform: Windows amd64, Intel Core i5-13420H, 12 logical processors.

## Implementation sequence

| Phase | Work | Outcome |
|---|---|---|
| Initialization | Preallocate BlockMax metadata map, consolidate blocks into arena, validate finite upper bounds | 48,791 → 133 allocations/op; startup latency target not met |
| Persistent engine | Load snapshot and analyzer once; reuse BM25 and adaptive ranker | CLI and HTTP share engine; request-local query state |
| HTTP | Add server command, bounded query inputs, health/readiness/stats | Concurrent loopback API |
| Snapshots | Atomic pointer publication with generation and load time | Existing readers retain old immutable snapshot; failed loads do not replace it |
| Administration | Fixed replacement path, bearer token, serialized reload | Live switch from 60k AG News to 100-document Books fixture verified |
| Admission | Nonblocking semaphore and atomic counters | HTTP 503 under saturation; permits released on exit |
| Cancellation | Context propagation through engine, DAAT, MaxScore, WAND, BlockMax and reference retrieval | Deterministic cancellation, equivalence and recovery tests passed |
| Reference optimization | Replace hash counting and sorting with sorted-list intersection/union | Boolean AND 24.99×, OR 18.36× faster vs initial cancellable implementation |
| Deadlines | Configurable 250 ms execution timeout | Live expensive requests returned 504 in all 100 repeated trials |
| Load tester | Standard-library HTTP client, worker-local statistics, warmup, exact percentile calculation, JSON report | 97.1% statement coverage; race checks passed |
| Network experiments | Client sweep, sustained run, ranking/strategy comparisons, capacity sweep | 74,038 successful RPS without errors at 100 clients; 72,134 RPS sustained at 64 clients |

## Engineering lessons
- Allocation count and allocated bytes are distinct from latency. Arena allocation sharply reduced GC-visible objects but did not reliably accelerate initialization.
- Publish a complete immutable engine, not individual mutable index components. Go GC keeps old snapshots alive while requests reference them.
- Cancellation is cooperative: periodically check context in candidate/posting loops, propagate errors through fallback paths, discard partial results. Sorting and some preparation remain non-interruptible internally.
- Keep the original exhaustive reference path independent for differential correctness testing. Sorted postings permit merge-based AND/OR without a counting map.
- Pruning is not automatically faster: for the tested short-query corpus, DAAT outperformed all other OR strategies. This motivates cost-based planning, not removal of pruning algorithms.
- Admission capacity and number of network clients are separate quantities. Capacity 64 was the best observed zero-error configuration at 100 clients; repeated trials remain necessary.

## Validation
Targeted tests, package regressions, race runs, `go test ./... -count=1`, `go vet ./...`, `go build ./cmd/...` passed in the submitted logs. Server statement coverage 95.7%; load tester 97.1%. No detected data races in the tested runs (not a proof of absence). Live deadline testing demonstrated 504 for expensive requests; a very short query once returned 200 under a 1 ns deadline, consistent with cooperative scheduling/timing limitations.

## Outcome and deviations
The persistent server was implemented on Day 8 ahead of the earlier roadmap. Browser UI and relevance evaluation remain pending. The initialization target (<5 ms), reliable warm P50 (<100 µs) and network P95 (<2 ms) at 100 concurrent clients remain open. At 64 clients, the sustained workload met both network tail-latency targets. No external search engine comparison has been completed.

See [benchmarks](benchmarks.md), [architecture](architecture.md), [study](study.md), [operations](operations.md) and [remaining work](next-steps.md).
