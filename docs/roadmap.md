# Search Engine — 10-Day Engineering Roadmap

> Updated 5 December 2026, Day 6 checkpoint. Implementation status is based on reported tests and benchmarks, not a fresh repository audit.

## Objective

Build a Go-first, single-machine web search engine from scratch: discover, download, process, index and rank at least **50,000 distinct permitted documents**, expose a working search interface, and publish reproducible performance and relevance benchmarks. The goal is to outperform selected baselines on explicitly measured workloads, not to claim superiority over general-purpose web search engines without evidence.

## Definition of done

- [x] 50,000+ unique indexed documents (60,000 imported AG News records).
- [x] Concurrent crawler with politeness and cancellation.
- [x] Persistent inverted index and BM25 baseline.
- [x] Functional search CLI.
- [x] Adaptive BM25 retrieval with differential tests and profiling.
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
| 6 | DAAT, MaxScore, WAND, block-max pruning, adaptive planner and CLI | [Progress](day-06/progress.md) · [Study](day-06/study.md) |


### Day 7 — High-performance index storage (proposed)
Study binary encoding, variable-length integers, delta coding, checksums, memory mapping and versioned formats. Build a versioned compact index with explicit bounds and corruption validation, atomic publication, backwards compatibility or conversion from GOB. Measure load time, disk size, memory and retrieval correctness. Memory mapping is optional if portability or time makes it impractical.

### Day 8 — Query language and relevance (proposed)
Study positional indexing, phrase retrieval and IR evaluation (Stanford chapters 2, 8). Add phrase/query syntax and positional data where feasible; evaluate baseline BM25 with labeled queries and held-out metrics (MRR@10, nDCG@10, Recall@100). Tune only after baseline quality is established.

### Day 9 — Search API and interface (proposed)
Build persistent concurrent HTTP service, bounded inputs, cancellation, safe snippets, local browser UI, health checks and optional caching. Test API and UI, escaping, stable ordering, concurrency and latency percentiles. Avoid per-request index loading.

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
