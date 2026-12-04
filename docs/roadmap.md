# Search Engine — 10-Day Engineering Roadmap

> Updated 4 December 2026, Day 5 checkpoint. Implementation status is based on reported tests and benchmarks, not a fresh repository audit.

## Objective

Build a Go-first, single-machine web search engine from scratch: discover, download, process, index and rank at least **50,000 distinct permitted documents**, expose a working search interface, and publish reproducible performance and relevance benchmarks. The goal is to outperform selected baselines on explicitly measured workloads, not to claim superiority over general-purpose web search engines without evidence.

## Definition of done

- [x] 50,000+ unique indexed documents (60,000 imported AG News records).
- [x] Concurrent crawler with politeness and cancellation.
- [x] Persistent inverted index and BM25 baseline.
- [x] Functional search CLI.
- [ ] Browser interface and HTTP API.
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

### Day 6 — Retrieval optimization and persistence

Study: Stanford IR chapters 4, 5, 7; Go pprof. Preserve reference ranking and test exact result counts, scores within numerical tolerance, and deterministic tie handling. Implement single-term fast path, rarest-first planning, direct intersections, DAAT AND/OR, then compare dense TAAT and adaptive execution if justified. Benchmark identical workloads and profile allocations. Investigate custom versioned binary snapshots, checksums and atomic publication after query hot paths. If time is limited, defer format replacement rather than compromise correctness.

Provisional targets: end-to-end <150 µs and <10 KB/query, 20k QPS concurrent on the same workload. These are goals, not measured outcomes. Baseline: 690.568 µs, 696,387 B/query, 7,138 QPS.

### Day 7 — Search API and interface
**Study:** Go net/http handlers, HTML templates, HTTP status codes, pagination and accessibility basics.

**Build:** `cmd/search` HTTP server; `/api/search`, `/healthz` and a clean server-rendered or lightweight JS interface. Include query input, result snippets, safe highlighted terms, latency, pagination and empty/error states. Bind locally by default.

**Acceptance:** end-to-end browser and API tests; bounded input and result sizes; escaped untrusted document content; stable ordering; usable keyboard navigation.

### Day 8 — Relevance and quality
**Study:** Stanford IR chapters 8 and 21 (evaluation and link analysis); near-duplicate detection concepts from chapter 19.

**Build:** evaluation dataset of 50+ labeled queries; tune BM25 on a development split; evaluate title boosts, phrase support or link authority as optional extensions. Explore near-duplicate detection only after baseline quality is established.

**Acceptance:** report MRR@10, nDCG@10 and optionally Recall@100 with a held-out query set; keep improvements only if they outperform baseline without unacceptable latency or memory cost.

### Day 9 — Scale and benchmark
**Study:** Go benchmark methodology, pprof, load testing, tail latency and reproducibility.

**Build:** full 50k-document index, benchmark harness for crawler, indexer and query server; capture CPU/heap profiles; optimize measured bottlenecks. Compare against simple sequential crawler and full-scan or Boolean ranking baselines. Optional external comparison (e.g. SQLite FTS5 or Bleve) requires identical corpus and comparable configurations.

**Acceptance:** >=50,000 unique indexed documents; record index build time, size, peak memory, query p50/p95/p99, throughput, relevance and test configuration. Suggested initial target: warm p95 below 100 ms at 10 queries/s on documented hardware; adjust based on measurements, not unsupported guarantees.

### Day 10 — Release and demonstration
**Build:** fix failures, finalize README and architecture, run full tests/race checks, produce reproducible benchmark report, tag release and record a demonstration. Verify clean-clone setup and index rebuild.

**Acceptance:** all minimum requirements demonstrated, benchmark raw data included, known limitations listed, corpus provenance documented, and search demo works from a saved index.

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
