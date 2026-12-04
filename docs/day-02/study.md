# Day 2 — Study: Concurrent crawling

> Reading record: roadmap recommendations and supplementary references are distinguished from confirmed learning discussions. Do not present every listed source as personally read. Links are reference pointers, not freshly verified.

## Concepts and references
Goroutines, channels, worker pools, mutexes, atomics, context cancellation, WaitGroup, shared state and race detection. Prior lessons explicitly discussed Go concurrency, crawler statistics and origin pacing.

Original roadmap readings:
- [Go pipelines and cancellation](https://go.dev/blog/pipelines)
- [Effective Go: concurrency](https://go.dev/doc/effective_go#concurrency)
- [Race detector](https://go.dev/doc/articles/race_detector)

Supplementary references:
- [context](https://pkg.go.dev/context)
- [sync](https://pkg.go.dev/sync)
- [sync/atomic](https://pkg.go.dev/sync/atomic)
- [testing](https://pkg.go.dev/testing)

## Apply the theory
A worker pool bounds active work. Synchronize shared mutable state; cancellation must reach blocked operations. A per-origin gate separates politeness from global parallelism. Race tests exercise executed paths, not every possible interleaving.

## Blog preparation
Explain the concept in your own words, show a small example, connect it to the implementation, and cite the sources you actually consulted.

[Progress](progress.md)
