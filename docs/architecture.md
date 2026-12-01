# SearchGO architecture

SearchGO runs a concurrent crawler on one machine. It produces a JSONL corpus for the planned offline indexer.

## Packages

- `cmd/crawler` validates flags and seeds, acquires process locks, opens the frontier and corpus, and starts the coordinator. It also handles startup reconciliation when resuming a crawl.
- `internal/crawler` coordinates workers, scheduling, retry and trap policy, sitemap discovery, statistics, durable group commits, and the lifecycle state machine. It exposes thread-safe live statistics without querying the database.
- `internal/dashboard` serves a local browser monitor and HTTP control API. It depends only on the standard library and receives status and control callbacks from `cmd/crawler`.
- `internal/frontier` owns the task contract and the memory and SQLite implementations. The SQLite backend owns task state transitions, batch operations, corpus metadata, and acknowledgement reconciliation. It reads recovery records from `internal/storage` and validates URLs with `internal/urlutil`.
- `internal/storage` owns documents, JSONL writing and recovery, content hashing, and ID assignment. Recovery uses `internal/urlutil` to validate document URLs.
- `internal/fetcher` handles HTTP fetching and response limits. Its sitemap fetch uses the bounded XML and gzip decoder in `internal/sitemap`.
- `internal/robots` caches robots.txt rules, paces requests per origin, and reads sitemap declarations. It uses `internal/urlutil` for origin normalization.
- `internal/parser` extracts metadata, text, and raw links from HTML. `internal/urlutil` handles URL resolution, normalization, and origin extraction.

The arrows show direct dependencies between repository packages.

```mermaid
flowchart LR
    CLI["cmd/crawler"] --> crawler & fetcher & frontier & robots & storage & urlutil & dashboard
    crawler --> fetcher & frontier & parser & robots & sitemap & storage & urlutil
    fetcher --> sitemap
    frontier --> storage & urlutil
    robots --> urlutil
    sitemap --> urlutil
    storage --> urlutil
```

## How a crawl runs

1. **Schedule.** The normalized seeds define the allowed origins. The coordinator claims eligible tasks in FIFO order, excluding in-flight or cooling-down origins. Each dispatched task reserves a slot against the document limit.
2. **Fetch.** A worker checks scope and robots.txt, waits for the origin's request slot, and fetches the page. The HTTP client applies its timeout and body limit, and automatic redirects are disabled. Valid redirect destinations are scheduled through the same frontier at the source depth, subject to scope and policy checks. The coordinator handles retry deadlines and origin cooldowns.
3. **Parse.** The worker extracts metadata, text, and links, resolves relative links against the page URL, and sends a result to the coordinator.
4. **Store and discover.** The coordinator checks discovery budgets and trap rules, enqueues eligible links, and saves unique documents. For SQLite group commits it synchronizes accepted documents and persists discovered children before acknowledging their parent tasks.

Robots.txt requests share the per-origin pacing budget. The CLI defaults to a two-second interval, and a longer applicable crawl delay takes precedence. A missing robots.txt (404 or 410) allows crawling with the configured delay. Optional sitemap discovery uses the same origin rules and pacing.

Ctrl+C cancels HTTP requests and pacing waits. The coordinator closes the jobs channel, waits for workers, and drains their results. The SQLite backend keeps recoverable work available across sessions. Interactive controls and the loopback dashboard share the lifecycle controller. Pause stops new claims at scheduling boundaries, drains outstanding work, flushes groups and synchronizes the corpus before marking the session paused. Resume restarts dispatch. Stop cancels the run context and invokes cleanup. Initial sitemap discovery is not independently pausable.

## Corpus format

The default output is `data/documents.jsonl`. The memory backend starts with an empty frontier and overwrites the selected output. A fresh SQLite crawl requires an unused database and output path. SQLite resume validates the output path and configuration fingerprint, inspects the existing JSONL, reconciles stored tasks, and appends from the next document ID.

| Fields | Contents |
| --- | --- |
| `id`, `url`, `depth` | Sequential ID starting at 1, page URL and crawl depth |
| `title`, `description`, `text` | Content extracted from the HTML |
| `links` | Unique normalized links found on the page, including links outside the crawl scope |
| `content_hash` | SHA-256 of the extracted text, used to detect duplicate documents |
| `fetched_at`, `size` | Fetch timestamp and response body size in bytes |

## Planned index and search service

The offline indexer will read JSONL one record at a time and use the same Unicode tokenization and case normalization as the query engine. Each term will map to a postings list sorted by document ID, with a term frequency for each document. A document table will hold lengths and metadata offsets. Bounded segments will let the indexer merge postings and publish a versioned snapshot atomically.

The query engine will use those postings to score matching documents with BM25. The initial parameters are `k1 = 1.2` and `b = 0.75`. A min-heap will keep the best K matches, with document ID breaking score ties. Titles, URLs and snippet text will come from stored metadata.

A local search server will serve the browser interface at `/`, ranked JSON results at `/api/search` and index readiness at `/healthz`. Queries will run against a saved snapshot. The service will bound query length and pagination and escape crawled text before displaying it.

See the [roadmap](roadmap.md) and [benchmark notes](benchmarks.md).
