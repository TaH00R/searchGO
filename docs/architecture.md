# Search Engine — Architecture

> Day 6 checkpoint, 5 December 2026. Reconstructed from the original Day 1 design and subsequent implementation reports. Proposed features are marked explicitly; exact current source signatures and configuration defaults were not audited.

## Goals

A Go-first search engine built around independently testable components. Target: 50,000+ distinct indexed documents, concurrent permitted crawling, BM25 ranking, browser search interface and reproducible benchmarks. Run locally on a single machine initially; avoid distributed services or external search engines for the core implementation. Standard library first, specialized libraries where justified.


## System overview

```mermaid
flowchart TD
 S[Permitted seeds] --> F[Persistent frontier]
 F --> W[Concurrent workers]
 W --> R[Robots and origin pacing]
 R --> H[HTTP fetcher]
 H --> P[Shared HTML DOM]
 P --> F
 P --> D[Document processing]
 D --> C[JSONL corpus]
 A[Offline AG News import] --> C
 C --> I[Index builder]
 I --> G[GOB snapshot]
 G --> Q[Query analysis and adaptive planner]
 Q --> R1[Reference / DAAT AND / DAAT OR]
 Q --> R2[MaxScore / WAND / BlockMax]
 R1 --> K[Top-K results]
 R2 --> K
 K --> CLI[Search CLI]
 K -. planned .-> API[HTTP API and browser UI]
```

## Repository components

| Package / command | Responsibility | Status |
|---|---|---|
| cmd/crawler | Crawl CLI | Implemented |
| internal/crawler | Coordination and workers | Implemented |
| internal/frontier | Queue, eligibility, persistence | Implemented |
| internal/fetcher | Bounded HTTP fetch | Implemented |
| internal/robots | Rules cache and pacing | Implemented |
| internal/parser, urlutil, sitemap | Discovery and URL processing | Implemented packages |
| internal/storage | JSONL, IDs and content deduplication | Implemented |
| internal/dashboard, cmd/corpuscheck | Crawl observability and corpus checks | Implemented packages |
| internal/document | Extraction, normalization, tokenization, optional stemming, fingerprints | Implemented |
| internal/index | Postings, statistics, persistence, adaptive ranked retrieval | Implemented |
| cmd/indexer, cmd/search | Build and query saved index | Implemented |
| Search HTTP API and browser UI | Query service | Planned |

## Acquisition and durability

Workers process permitted origins concurrently; shared origin state enforces request spacing and robots checks. Context cancellation and bounded fetch bodies limit work. Retry scheduling uses eligibility, backoff, jitter and Retry-After. SQLite frontier and JSONL document storage have distinct roles; recovery and grouped commits reduce overhead. Full crash-injection validation remains pending. Robots is not authorization; respect source permissions and licenses.

## Document contract

Extracted URL, title, description, headings, content, language, length and fingerprint flow into storage. The storage layer owns persisted IDs; document analysis uses tokens and term frequencies. Existing storage ContentHash and canonical document fingerprint are not interchangeable. Metadata-only processing avoids unnecessary full analysis in crawler workers. Index and query normalization must agree, including language and stopword/stemming configuration.

## Index and ranking

The index maps terms to sorted postings with document IDs and frequencies, plus document metadata and corpus statistics. GOB snapshots support save/reload. Boolean AND intersects lists; OR unions them. TF-IDF is a reference ranking baseline. BM25 uses positive IDF and precomputed length normalization. Top-K retains bounded results with deterministic tie handling. Serve concurrent queries from immutable snapshots; do not mutate shared index state during retrieval.

## Adaptive retrieval (Day 6)
`BM25Ranker.ExecuteReference` retains TAAT as an oracle. `Execute` uses direct DAAT AND/OR for ordinary BM25 and preserves exact counts. `AdaptiveRanker` wraps BM25 and `BlockMaxRanker`, with strategy selection based on DF, density, term count, posting workload and K. The pruning paths MaxScore, WAND and conservative block-max WAND return exact top-K under supported score assumptions, without requiring an exact total count. The default is exact count; optional counts may be unavailable (-1 with explicit false flag). Non-BM25 queries use reference execution. Scores are accumulated in original term order and ties use document ID. The index and score metadata are immutable during retrieval; rebuild metadata on configuration or corpus changes. GOB format is unchanged. CLI exposes strategy, block size and count policy.

## Current bottlenecks
Final CPU profile: scoring 34.69% flat, iterator Advance 22.74%, AND loop 16.76%. GOB Load accounts for 83.50% cumulative allocation traffic in the full benchmark process, including setup. Warm queries allocate 536 B/op versus 696,387 on Day 5. Future work: compact binary snapshots, checksums, optional memory mapping, hybrid seeks and metadata arenas. See [Day 6 report](day-06/progress.md).

## Future service design

HTTP API and browser UI should bound query length, result count and concurrency, escape document text, provide snippets, stable pagination and health checks. Atomic snapshot publication, versioned format, corruption checks and recovery tests are future hardening work. Do not claim production readiness until these and relevance evaluation are complete.

## Verification and budgets

See [benchmarks](benchmarks.md), [roadmap](roadmap.md) and daily journals. Compare against Bleve or SQLite FTS5 only with identical corpus, query semantics, top-K, hardware and measurement scope. Record cold/warm behavior, latency percentiles, throughput, peak memory and relevance. The 60k AG News index is not evidence of a 60k live crawl.
