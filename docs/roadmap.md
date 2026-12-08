# Search Engine — 10-Day Engineering Roadmap

The Day 1–8 journal records the completed milestones. The [refactor report](refactor.md) documents the package migration and its verification.

## Objective

Build a Go-first, single-machine web search engine from scratch: discover, download, process, index and rank at least **50,000 distinct permitted documents**, expose a working search interface, and publish reproducible performance and relevance benchmarks. The goal is to outperform selected baselines on explicitly measured workloads, not to claim superiority over general-purpose web search engines without evidence.

## Definition of done

- [x] 50,000+ unique indexed documents (60,000 imported AG News records).
- [x] Concurrent crawler with politeness and cancellation.
- [x] Persistent inverted index and BM25 baseline.
- [x] Functional search CLI.
- [x] Adaptive BM25 retrieval with differential tests and profiling.
- [x] Persistent HTTP API.
- [ ] Browser interface.
- [ ] Relevance evaluation and fair external comparisons.
- [ ] Final repository-wide verification, release and reproducibility audit.

## Completed milestones

| Day | Actual work | Evidence |
|---|---|---|
| 1 | Sequential crawler | [Progress](day-01/progress.md) · [Study](day-01/study.md) |
| 2 | Concurrent crawling | [Progress](day-02/progress.md) · [Study](day-02/study.md) |
| 3 | Reliability and persistence | [Progress](day-03/progress.md) · [Study](day-03/study.md) |
| 4 | Document processing and NLP | [Progress](day-04/progress.md) · [Study](day-04/study.md) |
| 5 | Inverted index and ranked retrieval | [Progress](day-05/progress.md) · [Study](day-05/study.md) |
| 6 | DAAT, MaxScore, WAND, block-max pruning, adaptive planner and CLI | [Progress](day-06/progress.md) · [Study](day-06/study.md) |
| 7 | SGIDX v1 with compressed postings, checksums and atomic file publication | [Progress](day-07/progress.md) · [Benchmarks](day-07/benchmarks.md) |

| 8 | Persistent concurrent HTTP service, cancellation, deadlines, network benchmarking | [Progress](day-08/progress.md) · [Benchmarks](day-08/benchmarks.md) |

### Day 8 — Persistent serving (completed engineering)
Implemented ahead of the original plan. Query language and relevance evaluation were deferred. Initialization and 100-client P95 targets remain open.

### Day 9 — Search interface (proposed)
Build browser UI on the existing HTTP API, safe result rendering, accessible controls and error states. Evaluate phrase/query syntax and relevance as scope permits.

### Day 10 — Scale, compare and release (proposed)
Run reproducible benchmarks against selected external baselines such as Bleve, Lucene or Tantivy, matching corpus, analyzer, scoring, K, count policy, hardware and measurement scope. Record cold/warm latency, p50/p95/p99, throughput, build time, size, memory and relevance. Verify clean build, corpus provenance, race tests and demo. No external superiority is established yet.

## Daily workflow

1. Read the relevant sections and implement the smallest working component.
2. Add deterministic tests before live network testing.
3. Measure behavior, record results and commit a daily checkpoint.
4. Update this roadmap with actual results and deviations.

## Scope priorities

**P0:** concurrent permitted crawling, 50k unique index, BM25, working UI, benchmarks. **P1:** resumability, robust snapshots, relevance tuning and profiling. **P2:** PageRank, phrase search, near-duplicates, autocomplete, distributed crawling and semantic retrieval. Defer P2 when it threatens P0.

## Reading hub

[Stanford IR book](https://nlp.stanford.edu/IR-book/) · [Go standard library](https://pkg.go.dev/std) · [Go blog](https://go.dev/blog/) · [RFC 9309](https://www.rfc-editor.org/rfc/rfc9309.html)

See [architecture](architecture.md) and [benchmark record](benchmarks.md).

See [Day 8 remaining work](day-08/next-steps.md) for specific unresolved performance objectives.
