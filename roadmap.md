# Search Engine — 10-Day Engineering Roadmap

> Status: Day 1 implementation complete (reported by developer). The 100-page crawl report has not been supplied. Days 2–10 are proposed milestones, not existing features.

## Objective

Build a Go-first, single-machine web search engine from scratch: discover, download, process, index and rank at least **50,000 distinct permitted documents**, expose a working search interface, and publish reproducible performance and relevance benchmarks. The goal is to outperform selected baselines on explicitly measured workloads, not to claim superiority over general-purpose web search engines without evidence.

## Definition of done

- [ ] At least 50,000 unique, successfully indexed documents (not just discovered URLs).
- [ ] Concurrent crawler with bounded work queues, per-origin politeness, robots.txt checks, scope restrictions and cancellation.
- [ ] Persistent inverted index, document metadata and BM25 ranking implemented in Go.
- [ ] Search API and usable browser interface with titles, URLs, snippets and pagination.
- [ ] Reproducible throughput, memory, latency and relevance benchmarks with corpus and hardware details.
- [ ] Unit/integration tests, race checks, setup instructions and documented limitations.

## Schedule

### Day 1 — Sequential crawler [implementation complete]
**Study:** Stanford IR book chapters 19 and 20.1; HTTP, DNS, URL resolution, HTML trees, BFS, robots.txt, JSONL.

**Build:** HTTP fetcher, DFS HTML parser, URL normalization, FIFO frontier and visited set, robots cache and request pacing, SHA-256 text deduplication, JSONL storage, CLI and crawl statistics.

**Acceptance:** crawl and store 100 unique permitted pages; verify unique URLs and hashes. Preserve the output and report as the sequential benchmark baseline. Existing frontier, robots and storage tests passed on the developer's machine before final integration; final integrated build and 100-document report remain to be recorded.

### Day 2 — Concurrent crawling
**Study:** [Go concurrency patterns: pipelines and cancellation](https://go.dev/blog/pipelines), [Effective Go: concurrency](https://go.dev/doc/effective_go#concurrency), [race detector](https://go.dev/doc/articles/race_detector).

**Build:** bounded worker pool, coordinator-owned deduplication and queue, per-origin scheduling, single storage writer, cancellation through HTTP and timers, bounded retries and Retry-After handling. Support multiple explicitly permitted seed origins. Keep redirects disabled until each hop can be validated.

**Acceptance:** local test server verifies no duplicates, no exceeded document cap, no prohibited requests, no same-origin pacing violations, clean shutdown and `go test -race ./...` passes. Compare 1, 4, 8 and 16 workers on identical permitted multi-origin workloads. Target 1,000 unique documents where available.

### Day 3 — Crawl reliability and corpus acquisition
**Study:** Stanford IR chapter 20.2 (crawler architecture); [RFC 9309](https://www.rfc-editor.org/rfc/rfc9309.html); Go profiling basics.

**Build:** persistent crawl checkpoints, URL states, bounded retry schedule, restart-safe IDs and content hashes, controlled redirects or documented skip behavior, host budgets, URL trap filters, metrics and crawl configuration. Prepare a diverse, explicitly permitted seed list and/or licensed offline corpus adapter. Improve charset handling and basic boilerplate removal.

**Acceptance:** interrupt and resume without duplicate stored IDs or documents; demonstrate bounded queue and retry behavior. Target 5,000–10,000 documents and begin corpus collection early enough for Day 10. Use offline licensed data if live crawl permissions or bandwidth prevent the target; report provenance and separate live versus imported counts.

### Day 4 — Text processing and inverted index
**Study:** Stanford IR chapters 1, 2 and 4 (Boolean retrieval, term vocabulary, index construction).

**Build:** consistent Unicode tokenization and case normalization, optional stopword policy, term frequency, document length, dictionary and sorted postings. Stream JSONL into the index; store metadata separately. Implement AND/OR queries as a correctness baseline.

**Acceptance:** deterministic tiny-corpus tests for tokenization, posting order, document frequency and Boolean queries; index at least 10,000 available documents without loading the complete raw corpus into memory.

### Day 5 — BM25 retrieval
**Study:** Stanford IR chapters 6, 7 and 11 (scoring, efficient scoring and probabilistic retrieval).

**Build:** BM25 with positive IDF, configurable k1/b, top-K min-heap, query normalization, deterministic tie-breaking, title/body weighting only as a separately evaluated extension. Generate safe snippets.

**Acceptance:** hand-calculated scores agree with tests; relevant documents rank above known distractors; top-K matches full-sort baseline; evaluate at least 30 labeled queries.

### Day 6 — Persistent index and efficiency
**Study:** Stanford IR chapters 4 and 5 (index construction and compression); [Go pprof](https://go.dev/blog/pprof).

**Build:** versioned on-disk index, segment construction, sorted postings with delta/varint encoding if benchmarks justify it, metadata offsets, atomic publication of index snapshots, memory profiling and cold/warm startup measurements.

**Acceptance:** rebuild/load yields identical results; corrupted/truncated files fail clearly; query service can use a persisted index without recrawling. Target 25,000+ indexed documents as corpus becomes available.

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

## Benchmark log

| Milestone | Documents | Workers | Duration | Docs/sec | Peak RAM | Notes |
|---|---:|---:|---:|---:|---:|---|
| Day 1 baseline | TBD | 1 | TBD | TBD | TBD | Save actual crawl report |
| Day 2 concurrency | TBD | TBD | TBD | TBD | TBD | Same workload comparison |
| Day 9 full corpus | TBD | TBD | TBD | TBD | TBD | Include hardware and corpus |

## Reading hub

- [Introduction to Information Retrieval — online book](https://nlp.stanford.edu/IR-book/)
- [Go standard library documentation](https://pkg.go.dev/std)
- [Go blog](https://go.dev/blog/)
- [Robots Exclusion Protocol — RFC 9309](https://www.rfc-editor.org/rfc/rfc9309.html)

See [architecture.md](architecture.md) for the design and data contracts.
