# Day 8 — Study notes and reading references

These are learning topics practiced during implementation and recommended references for a technical blog. They are not a claim that every linked resource was personally read.

| Topic | Concept practiced | Reference |
|---|---|---|
| Persistent search | Amortize index initialization across requests | [Stanford IR book](https://nlp.stanford.edu/IR-book/) |
| Immutable snapshots | Atomic publication and memory visibility | [Go memory model](https://go.dev/ref/mem), [sync/atomic](https://pkg.go.dev/sync/atomic) |
| HTTP | Connection reuse, handler lifecycle, server shutdown and timeouts | [net/http](https://pkg.go.dev/net/http) |
| Cooperative cancellation | Context propagation, deadline errors, cancellation checkpoints | [Go context](https://pkg.go.dev/context), [Go blog: Context](https://go.dev/blog/context) |
| Concurrency bounds | Buffered channels as semaphores; fail-fast overload | [Effective Go](https://go.dev/doc/effective_go#concurrency) |
| Race testing | Detect unsafe shared memory access in exercised paths | [Go race detector](https://go.dev/doc/articles/race_detector) |
| Profiling | Distinguish CPU time, allocations, allocation volume and retained heap | [Go diagnostics](https://go.dev/doc/diagnostics), [runtime/pprof](https://pkg.go.dev/runtime/pprof) |
| Retrieval | Sorted posting-list intersection, exhaustive scoring and pruning | [Stanford IR book](https://nlp.stanford.edu/IR-book/), chapters 1 and 6–7; Day 6 study notes |
| Benchmark design | Warmup, repeated trials, benchmark memory metrics | [testing](https://pkg.go.dev/testing), [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) |
| HTTP status semantics | 503 overload vs 504 timeout | [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110.html) |

## Concepts to explain in a blog
1. Why a CLI that loads an index for each query differs from a persistent engine.
2. How atomic pointer publication permits concurrent readers during reload.
3. Why cancellation is not the same as killing a goroutine; why a periodic checkpoint trades responsiveness for overhead.
4. Why sorted merging eliminated a hash-map allocation and sorting cost.
5. Why parallel benchmark ns/op is inverse aggregate throughput, not request latency.
6. How nearest-rank percentiles are calculated: sort N samples; select index ceil(pN/100)-1, clamped to the valid range.
7. Why closed-loop clients can hide queueing under a fixed arrival rate (coordinated omission).
8. Why pruning overhead can outweigh fewer scored candidates for small corpora.

## Follow-up study
Cost-based strategy selection, positional indexing and relevance judgments, bounded histograms, fixed-rate load generation, high-resolution timing on Windows, comparative IR benchmarking. Verify actual sources read before publishing a first-person learning journal.
