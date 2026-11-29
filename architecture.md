# Search Engine — Architecture

> Design version: 0.1 / Day 1 baseline. **Current** means present in the Day 1 source bundle; **planned** means a proposed design, not implemented or benchmarked. The developer reports Day 1 complete; final build and live crawl metrics have not been provided.

## 1. Goals and constraints

A Go-first search engine built around independently testable components. Target: 50,000+ distinct indexed documents, concurrent permitted crawling, BM25 ranking, browser search interface and reproducible benchmarks. Run locally on a single machine initially; avoid distributed services or external search engines for the core implementation. Standard library first, specialized libraries where justified.

## 2. System overview

```mermaid
flowchart TD
    S[Permitted seed URLs] --> F[URL frontier]
    F --> R[Scope / robots / pacing]
    R --> H[HTTP fetcher]
    H --> P[HTML parser]
    P --> U[URL normalization]
    U --> F
    P --> D[Document deduplication and JSONL]
    U --> D
    D --> I[Planned: tokenizer and index builder]
    I --> X[Planned: persistent inverted index]
    X --> Q[Planned: BM25 query engine]
    W[Planned: HTTP API and browser UI] <--> Q
    D --> M[Planned: metadata lookup]
    M --> Q
```

The crawl and index paths are decoupled. Ranking can be changed without recrawling. Queries should use an immutable index snapshot, never access live websites.

## 3. Current repository (Day 1)

```text
search-engine/
  cmd/crawler/main.go
  internal/crawler/
    crawler.go          # orchestration, scope, stats
    fetcher.go          # HTTP, timeout, bounded HTML body
    parser.go           # DFS HTML extraction
    url.go              # resolution and normalization
    frontier.go         # FIFO queue and seen set
    robots.go           # robots cache and pacing
    storage.go          # buffered JSONL and content hashes
    crawler_test.go     # integration test
    frontier_test.go
    robots_test.go
    storage_test.go
  go.mod
  README.md
  data/                 # generated at runtime
```

Module: `search-engine`; Go version in supplied module: 1.23.2. Dependencies in Day 1 bundle: `golang.org/x/net v0.33.0` and `github.com/temoto/robotstxt v1.1.2`. Use `go mod tidy` to resolve dependencies and generate `go.sum` if missing.

## 4. Crawler (current)

| Component | Main contract | Responsibility |
|---|---|---|
| Fetcher | `Fetch`, `FetchContext` | Reuse HTTP client, validate 200/HTML, limit body, expose status errors |
| Parser | `Parse([]byte)` | Extract title, description, text and raw links using DFS |
| URL processor | `ResolveURL`, `NormalizeURL`, `ProcessLinks` | Resolve relative links; reject unsupported schemes/credentials; conservative normalization |
| Frontier | `Push`, `Pop`, `Seen`, `Discovered` | Slice-based FIFO with head index, global seen set, depth |
| Robots manager | `Allowed`, `Wait` | Origin-based robots rules, expiration and request spacing |
| Storage | `Save`, `Count`, `Flush`, `Close` | Sequential IDs, SHA-256 extracted-text deduplication, buffered JSONL |
| Crawler | `NewCrawler`, `Run(ctx)` | Coordinate pipeline, enforce limits/scope, collect statistics |

### Sequential processing

Normalize seeds → enqueue → pop → check scope → check robots → wait → fetch → parse → normalize links → enqueue new links → skip empty/duplicate text → store → repeat. Stop at document limit, attempt limit, cancellation or frontier exhaustion. Link discovery occurs even for duplicate content.

### Safety and defaults

- Scope is the exact allowed origin (scheme, host, port); default CLI scope is seed origin only.
- Default timeout 10 seconds, HTML body cap 5 MiB, CLI delay 2 seconds (minimum 1 second).
- Default limits: 100 stored pages, depth 3, 1,000 attempts, 50,000 discovered URLs.
- No automatic redirects; page 429/503 blocks an origin for the remainder of the run.
- Robots errors handled conservatively; robots rules cached. Robots is not access authorization. Crawl only permitted sources and respect applicable terms and licenses.
- Current cancellation reaches page requests; robots waits/requests can finish first.

## 5. Concurrent crawler (planned)

```mermaid
flowchart LR
    C[Coordinator / URL states] --> S[Host-aware scheduler]
    S --> J[Bounded jobs]
    J --> W1[Worker 1]
    J --> W2[Worker 2]
    J --> WN[Worker N]
    W1 --> R[Bounded results]
    W2 --> R
    WN --> R
    R --> C
    C --> D[Single document writer]
```

**Ownership:** one coordinator owns URL state, frontier, per-origin in-flight counts and stopping conditions. Workers fetch and parse independent jobs; one writer owns IDs, content hashes and persistent writes. Use bounded channels, context cancellation and `sync.WaitGroup` for lifetime management. Do not share Day 1 maps across workers without synchronization.

**Scheduler:** per-origin queues plus min-heap ordered by next eligible time; one request per origin initially, global worker cap, independent hosts progress while others wait. Robots fetches share the same pacing budget and use a single in-flight cache load. Apply Retry-After and capped exponential backoff with jitter; no indefinite retry. Each redirect hop, if enabled, must satisfy scope, permission and pacing checks before request.

**URL states:** discovered → queued → in-flight → fetched/failed/blocked; retryable failures return to queued with an eligibility time and bounded retry count. Final states are recorded for resumption. Keep separate counts for attempts, successful fetches and unique accepted documents.

**Termination:** coordinator stops dispatching when capacity is exhausted; reserve document slots or enforce the cap centrally at commit time. Detect completion only when queues and in-flight jobs are empty. Drain or cancel outstanding work, close channels from their owning producer, flush writer and join goroutines. Persist checkpoints and recover incomplete writes explicitly. Avoid unbounded queue growth and cyclic blocking between result handling and dispatch.

## 6. Document storage

Current JSONL records contain `id`, `url`, `title`, `description`, `text`, `links`, `content_hash`, `depth`, `fetched_at`, and a byte-size field (confirm the JSON tag in local `Document` before introducing a new reader). IDs are uint64, assigned from 1. Hash is SHA-256 of extracted text. The current output overwrites an existing file; it is not resumable and does not preserve raw HTML.

Planned: versioned schema, explicit byte-size units, provenance and corpus/source metadata; separate crawl-state checkpoint; recover IDs and hashes on restart. Write complete lines and validate JSONL before indexing. Define whether duplicate text with different titles is intentionally merged. Retain graph aliases separately if link analysis requires them. Never render stored text as trusted HTML.

## 7. Index builder (planned)

Pipeline: JSONL stream → tokenizer → term frequencies and document lengths → sorted postings → segment files → index manifest. Use the same analyzer for queries and documents. Normalize Unicode consistently, case-fold, define punctuation boundaries and document any stopword/stemming policy. Keep title and body metadata; start with body BM25 and evaluate field weighting later.

Suggested structures (illustrative, not implemented):

```go
type Posting struct {
    DocID uint64
    TF uint32
}
type TermInfo struct {
    Offset uint64
    Length uint64
    DF uint32
}
```

Dictionary maps terms to postings metadata; postings are sorted by DocID. Document table stores length and offsets to metadata/snippet text. Corpus statistics include N and average document length. Boolean intersection uses sorted-list merge. For scale, flush bounded-memory segments and merge them; delta/varint compression is optional and must be measured. Publish versioned snapshots atomically, with checksums and schema/analyzer versions; preserve old snapshot until successful load of new one.

## 8. Ranking and query execution (planned)

BM25 baseline for query terms t:

```text
IDF(t) = ln(1 + (N - df(t) + 0.5) / (df(t) + 0.5))
score(d,q) = sum over unique query terms t:
  IDF(t) * tf(t,d) * (k1 + 1) /
  (tf(t,d) + k1 * (1 - b + b * dl(d)/avgdl))
```

Start with k1=1.2 and b=0.75; tune on development queries. Guard empty corpus/zero average length. Retrieve candidate documents from union of postings; accumulate scores, select top K via min-heap, sort final results by descending score then ascending DocID. For C scored candidates, selection costs O(C log K), excluding postings traversal. Generate snippets from stored text and escape all HTML. Optional phrase search requires positions or verified text matching; link authority and title boosts are separate experiments.

## 9. Search API and UI (planned)

| Endpoint | Behavior |
|---|---|
| `GET /` | Search interface |
| `GET /api/search?q=go&limit=10&offset=0` | Ranked JSON results with query, elapsed time, pagination and results |
| `GET /healthz` | Reports readiness and loaded snapshot |

Result fields: `id`, `url`, `title`, `snippet`, `score`. Validate query length and pagination; cap candidate work/result window; use context deadlines. Return 400 for invalid requests, 503 if index unavailable and 500 for unexpected failures. Bind localhost by default. Escape content using `html/template` or DOM text APIs; allow only HTTP(S) result URLs. Never let query input trigger arbitrary fetches. Search UI should support keyboard navigation, clear empty states and accessible markup.

## 10. Proposed repository evolution

```text
cmd/
  crawler/          # existing
  indexer/          # planned offline build CLI
  search/           # planned HTTP service
internal/
  crawler/          # existing, concurrency changes planned
  analyzer/         # planned shared tokenizer
  index/            # planned writer, reader, postings, manifest
  ranking/          # planned BM25
  search/           # planned query orchestration
  server/           # planned HTTP handlers
  benchmark/        # planned harness helpers
web/                # planned UI assets/templates
data/               # generated corpus, crawl state and snapshots
benchmarks/         # planned reproducible results and query judgments
```

Package dependencies should flow from CLI/server toward interfaces and core packages; ranking must not depend on HTTP handlers or crawler internals. Keep shared document schema stable or introduce an explicitly versioned adapter.

## 11. Engineering budgets and tradeoffs

| Concern | Design decision | Limitation |
|---|---|---|
| Scale | Single machine, bounded queues, streamed index | Not internet-scale distributed crawling |
| Deduplication | Exact normalized URLs and text hashes | Near duplicates remain |
| Storage | JSONL corpus, immutable index snapshots | No transactional DB initially |
| Ranking | BM25 baseline | No semantic retrieval by default |
| Politeness | Per-origin scheduler and fail-closed policy | Throughput constrained by permissions and latency |
| Rendering | Static HTML parsing | No JavaScript execution initially |

50,000 documents at an assumed mean of 20 KiB extracted record size require about 0.95 GiB of corpus storage (illustrative, not measured); index, checkpoints and temporary segments add overhead. Measure actual record sizes, disk usage and peak heap before choosing memory budgets. At two seconds per request on one origin, 50,000 fetches alone require roughly 28 hours; obtain enough permitted origins or licensed offline data rather than reducing politeness to meet deadlines.

## 12. Verification and observability

- Unit tests: normalization, frontier, robots rules, hashing, analyzer, postings, BM25 arithmetic.
- Integration tests: local HTTP fixture for robots, duplicate pages, rate limits, redirects, cancellation, resume, and end-to-end search.
- Concurrency: `go test -race ./...`; assert bounded workers, no duplicate IDs and no over-limit writes.
- Benchmarks: docs/sec, successful/blocked/failed counts, index build time, disk size, peak heap, query p50/p95/p99, QPS, MRR@10 and nDCG@10. Record Go version, CPU, RAM, corpus, worker count, cache state and query workload.
- Compare sequential vs concurrent on the same permitted fixture; BM25 top-K vs full-sort correctness; measure relevance on held-out judgments. External comparisons are optional and must use comparable configurations.

## 13. Current run and known gaps

```sh
go mod tidy
go test ./... -v
go vet ./...
go run ./cmd/crawler -seed https://books.toscrape.com/ -limit 100 -depth 3 -delay 2s -output data/documents.jsonl
```

Use a permitted test site and check its rules. Verify unique URLs and hashes and retain crawl statistics. The supplied final Day 1 package was formatted but not fully compiled in its packaging environment due to dependency network restrictions; the user's earlier module tests passed. Current code remains sequential, non-resumable, and has basic text extraction. All concurrent/index/ranking/API features above are proposals. See [roadmap.md](roadmap.md) for milestones and acceptance criteria.
