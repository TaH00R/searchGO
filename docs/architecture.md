# SearchGO architecture

SearchGO is a Go modular monolith. Six commands share the same internal packages and run as separate local processes. The crawl dashboard runs inside the crawler.

## Data flow

```mermaid
flowchart LR
    Seeds[Seed URLs] --> Crawl[Crawl engine]
    Crawl <--> Frontier[Memory or SQLite frontier]
    Crawl --> Corpus[JSONL corpus]
    Crawl --> Dashboard[Loopback dashboard]
    Corpus --> Build[Index construction]
    Build --> Save[Atomic index publication]
    Save --> Snapshots[SGIDX or GOB]
    Snapshots --> Load[Index loading]
    Load --> Retrieve[Ranked and Boolean retrieval]
    Query[Query analysis] --> Retrieve
    Retrieve --> Results[CLI and HTTP results]
    Results --> Browser[Embedded browser UI]
```

## Package boundaries

| Package | Responsibility |
|---|---|
| `cmd/{crawler,indexer,search,corpuscheck,server,loadtest}` | Flags, process exit, signal handling and delegation |
| `internal/app/{crawl,index,search,corpuscheck,server,loadtest}` | Application wiring, operational validation and reporting. Crawl owns locks, resume setup, dashboard wiring and interactive controls |
| `internal/crawl/engine` | Scheduler, workers, lifecycle, retries, traps, redirects, sitemap discovery, group commits and metrics |
| `internal/crawl/{frontier,fetcher,robots,sitemap,parser}` | Queue backends, bounded HTTP fetches, robots rules and pacing, sitemap parsing, and shared HTML parsing |
| `internal/corpus` | JSONL storage, deduplication, exclusive creation, inspection and recovery |
| `internal/document` and `document/analysis` | Document model, extraction, processing, fingerprints, and shared query and document analysis |
| `internal/index` | Posting and document models, index construction, Boolean lookup and collection statistics |
| `internal/retrieval` | TF-IDF, BM25, top-K selection, DAAT, MaxScore, WAND, BlockMax and adaptive planning |
| `internal/index/codec/{gob,sgidx}` and `internal/index/postings` | Snapshot encoding and decoding, posting compression and varints |
| `internal/persistence` | Format detection, extension resolution, file I/O and atomic publication |
| `internal/dashboard` and `internal/urlutil` | Loopback monitoring and controls with embedded assets, and shared URL normalization and origin handling |

Commands import apps. Retrieval, codecs and posting compression use the index model. Persistence calls the codecs. The index never imports retrieval, persistence or codecs. The crawl engine uses crawl components, documents and corpus storage. The SQLite frontier uses corpus recovery metadata to reconcile durable crawl progress.

## Durability and retrieval

The crawler holds corpus and SQLite locks across their operational lifetimes. Group commits coordinate durable JSONL and frontier progress. On resume, the application checks the saved crawl configuration and corpus identity, then reconciles frontier state with the recoverable JSONL prefix. Memory crawls use the same processing and navigation logic with an in-memory frontier.

Extraction and fingerprinting share whitespace rules with document analysis. Query analysis uses the configuration stored in the snapshot. SGIDX v1 retains its limits, checksum and compact parallel reconstruction. GOB retains the versioned snapshot schema. The codecs adopt decoded maps and arenas without copying them. Serialization borrows the existing backing collections through an index-internal access type. Treat a published index as immutable while it is being encoded or queried.

Retrieval reads postings and document lengths through allocation-free accessors. The rankers preserve query term order when scoring and use document IDs to break score ties. The planner selects among reference, DAAT and pruning strategies. The default requires an exact total match count. With optional counts, pruning can return exact top-K with the count explicitly marked unavailable.

## Dashboard

The crawler binds the dashboard to loopback and prints its URL. `GET /`, `/style.css` and `/app.js` serve the embedded assets. `GET /api/status` returns telemetry. `POST /api/control` accepts pause, resume and stop with the page's control token and validates the request Host and Origin. The application keeps the final snapshot available for the configured hold interval.

See the [SGIDX v1 specification](day-07/sgidx-specification.md), [benchmark ledger](benchmarks.md) and [refactor validation](refactor.md).

## Day 8 — Persistent serving

The CLI and HTTP API share a persistent engine; the server atomically publishes immutable engine snapshots and supports authenticated reload, admission control and cooperative request deadlines. The standalone load tester uses the HTTP API only. See the [service architecture](day-08/architecture.md) and [operations runbook](day-08/operations.md).

## Day 9 — Browser and query expansion

`internal/query` owns an immutable sorted vocabulary and document-frequency-ranked prefix expansion. `internal/webui` serves embedded search assets independently of the crawl dashboard. The server exposes `/suggest` and explicit static routes; browser search uses the existing API. Expanded AND queries use grouped reference retrieval, while exact queries retain their planner. See [Day 9 architecture](day-09/architecture.md).


## Day 10 update — 9 December 2026

The Windows Bleve comparison is recorded in [Day 10 benchmarks](day-10/benchmarks.md). The original 60k latency milestone is met; release cleanup and other competitors remain pending. See [progress](day-10/progress.md), [limitations](day-10/limitations.md) and [next steps](day-10/next-steps.md). Earlier sections are historical records.


## Final benchmark extension

See [Linux competitive results](day-10/linux-benchmarks.md), [Wikipedia scalability](day-10/scalability.md) and [release limitations](day-10/limitations.md). These are historical measurements; final release validation remains pending.
