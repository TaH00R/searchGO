# Search Engine — Architecture

> Day 5 checkpoint, 4 December 2026. Reconstructed from the original Day 1 design and subsequent implementation reports. Proposed features are marked explicitly; exact current source signatures and configuration defaults were not audited.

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
 G --> Q[Boolean / TF-IDF / BM25]
 Q --> K[Top-K results]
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
| internal/index | Postings, statistics, persistence, Boolean and ranked retrieval | Implemented |
| cmd/indexer, cmd/search | Build and query saved index | Implemented |
| Search HTTP API and browser UI | Query service | Planned |

## Acquisition and durability

Workers process permitted origins concurrently; shared origin state enforces request spacing and robots checks. Context cancellation and bounded fetch bodies limit work. Retry scheduling uses eligibility, backoff, jitter and Retry-After. SQLite frontier and JSONL document storage have distinct roles; recovery and grouped commits reduce overhead. Full crash-injection validation remains pending. Robots is not authorization; respect source permissions and licenses.

## Document contract

Extracted URL, title, description, headings, content, language, length and fingerprint flow into storage. The storage layer owns persisted IDs; document analysis uses tokens and term frequencies. Existing storage ContentHash and canonical document fingerprint are not interchangeable. Metadata-only processing avoids unnecessary full analysis in crawler workers. Index and query normalization must agree, including language and stopword/stemming configuration.

## Index and ranking

The index maps terms to sorted postings with document IDs and frequencies, plus document metadata and corpus statistics. GOB snapshots support save/reload. Boolean AND intersects lists; OR unions them. TF-IDF is a reference ranking baseline. BM25 uses positive IDF and precomputed length normalization. Top-K retains bounded results with deterministic tie handling. Serve concurrent queries from immutable snapshots; do not mutate shared index state during retrieval.

## Current execution bottleneck

Current BM25 execution uses term-at-a-time score accumulation and intermediate Boolean posting-ID slices. Profiling identifies score accumulation (84.23% of allocated bytes), posting IDs (7.60%) and intersection (7.09%). Day 6 proposes direct DAAT traversal, rarest-first AND, OR merge, and single-term fast paths. Keep exact match counts and ranking semantics; compare with reference before switching. GOB loading allocates substantially; custom binary format is planned, not implemented.

## Future service design

HTTP API and browser UI should bound query length, result count and concurrency, escape document text, provide snippets, stable pagination and health checks. Atomic snapshot publication, versioned format, corruption checks and recovery tests are future hardening work. Do not claim production readiness until these and relevance evaluation are complete.

## Verification and budgets

See [benchmarks](benchmarks.md), [roadmap](roadmap.md) and daily journals. Compare against Bleve or SQLite FTS5 only with identical corpus, query semantics, top-K, hardware and measurement scope. Record cold/warm behavior, latency percentiles, throughput, peak memory and relevance. The 60k AG News index is not evidence of a 60k live crawl.
