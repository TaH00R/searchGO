# SearchGO

a search engine built from scratch in go because apparently using an existing one wasn't complicated enough.

the goal was to search over 50,000 documents from a browser in under 20 ms. we ended up searching 60,000 in 3.3 ms (median), then indexed a million wikipedia articles just to see what would happen. surprisingly, something actually went according to plan.

| current progress | demo video |
| --- | --- |
| the ten-day build is complete | [![Animated SearchGO demo](demo/SearchGO-showcase.gif)](demo/SearchGO-showcase.mp4) |

## how fast is it?

tested on my i5-13420h laptop with 60,000 ag news documents.

### browser performance

| metric | result |
|---|---:|
| indexed documents | 60,000 |
| unique terms | 48,514 |
| average latency | 3.461 ms |
| median latency | 3.3 ms |
| p95 latency | 4.7 ms |
| p99 latency | 5.3 ms |
| maximum latency | 6.6 ms |
| searches under 20 ms | 200/200 |
| failed searches | 0 |

the original goal was 20 ms. turns out we had some room to spare.

### backend performance

| metric | result |
|---|---:|
| peak in-process throughput | 187,262 queries/s |
| peak error-free http throughput | 74,038 requests/s |
| sustained http throughput | 72,133 requests/s |
| sustained p95 latency | 1.681 ms |
| sustained p99 latency | 2.530 ms |
| concurrent clients tested | 256 |

processed 8.65 million requests over two minutes without a single failed request. my laptop survived, somehow.

the browser benchmark measures query-to-dom latency over 200 sequential searches with 20 warm-up queries and a mix of exact and prefix searches. the backend benchmarks use eight repeated queries. everything runs on localhost.

not claiming to have beaten google just yet.

more numbers and methodology in the [benchmark reports](docs/benchmarks.md).

## what happened at a million documents?

| metric | result |
|---|---:|
| documents | 1,000,000 |
| index build | 90.05 s |
| index size | 519.60 MiB |
| server resident memory | 2.90 GiB |
| best median http throughput | 4,205 requests/s |
| single-client p99 (or, nonexact) | 4.692 ms |
| p99 at 48 clients (or, nonexact) | 47.210 ms |

all four tested retrieval configurations stayed below 20 ms median round p99 at 12 clients. at 48 clients, none did. apparently memory bandwidth and cpu time aren't unlimited (the actual bottleneck still needs profiling).

we also compared against bleve, tantivy, lucene, meilisearch, typesense and elasticsearch on 60k ag news documents. searchgo did well on these workloads, but tantivy and lucene won some configurations. different engines, different trade-offs.

[linux comparisons](docs/day-10/linux-benchmarks.md) · [scalability results](docs/day-10/scalability.md) · [limitations](docs/day-10/limitations.md)

## what's implemented?

- concurrent web crawler with robots.txt support, retries and resumable crawling.
- interactive terminal controls and a live crawler dashboard.
- document extraction, tokenization, stemming and deduplication.
- inverted index with a custom binary storage format (sgidx).
- bm25, tf-idf and boolean ranking.
- daat, maxscore, wand and blockmax retrieval.
- adaptive query planning.
- concurrent http server with atomic index reloading.
- admission control, cooperative cancellation and configurable deadlines.
- frequency-aware prefix matching and grouped boolean query expansion.
- autocomplete with debouncing, cancellation and keyboard navigation.
- browser interface embedded directly into the go executable.
- query execution inspector with retrieval statistics and timings.
- custom benchmarking and load-testing tools.

no external search engine doing the heavy lifting. no frontend framework either. just go and a questionable amount of free time.

## a small relevance problem

searching `new yor` initially returned xerox as the top result instead of anything related to new york.

turns out blindly expanding prefixes and letting bm25 rank rare terms was a terrible idea.

frequency-aware expansion fixed that.

| metric | before | after |
|---|---:|---:|
| top-10 overlap with `new york` | 10% | 100% |
| matching documents | 3,118 | 3,109 |

both queries now return the same top ten documents in the same order for this test case.

more about that little disaster in the [day 9 notes](docs/day-09/progress.md).

## getting started

requires go 1.26 or later.

```powershell
go build ./cmd/...
go test ./... -count=1
go vet ./...
```

for race detection, you'll also need cgo and a c compiler.

```powershell
go test -race ./... -count=1
```

### crawl something

```powershell
go run ./cmd/crawler -seed https://example.com/ -output data/documents.jsonl
```

for persistent crawling with a sqlite frontier:

```powershell
go run ./cmd/crawler -seed https://example.com/ -frontier sqlite -frontier-db data/crawl.db -output data/documents.jsonl
```

add `-resume` to continue an existing crawl, or `-interactive -dashboard` to watch it work.

please respect robots.txt and don't use someone else's website as a stress-testing playground.

### build an index

```powershell
go run ./cmd/indexer -input data/documents.jsonl -output data/index/search.sgidx
```

### search from the terminal

```powershell
go run ./cmd/search -index data/index/search.sgidx -q "search engine"
```

### search from the browser

```powershell
go run ./cmd/server -index data/index/search.sgidx -addr 127.0.0.1:9090
```

open [localhost:9090](http://127.0.0.1:9090) and search away.

you can change ranking algorithms, retrieval strategies and query modes directly from the interface. there's also an execution inspector if you're curious about what happens behind the search box.

### use the api

```powershell
curl.exe "http://127.0.0.1:9090/search?q=new+yor"
```

autocomplete:

```powershell
curl.exe "http://127.0.0.1:9090/suggest?q=new+yor&k=5"
```

### benchmark it

```powershell
go run ./cmd/loadtest -workers 64 -duration 15s -warmup 3s
```

## project structure

```text
cmd/           executables
internal/      crawler, indexing, retrieval and server internals
benchmarks/    benchmark tools and results
docs/          architecture, progress and study notes
data/          crawled documents and indexes
```

## the 10-day build

- [x] day 1 — build a crawler
- [x] day 2 — make it concurrent and faster
- [x] day 3 — retries, scheduling and resilience
- [x] day 4 — document processing
- [x] day 5 — inverted index and bm25
- [x] day 6 — advanced retrieval algorithms
- [x] day 7 — binary persistence and adaptive planning
- [x] day 8 — concurrent search server and network benchmarks
- [x] day 9 — give the engine an actual face
- [x] day 10 — external benchmarking and scalability (release checks pending)

the original performance goal has been met. the release is still a separate step.

## documentation

i'm documenting the entire process, including what worked, what didn't, and the occasional optimization that somehow made everything slower.

- [architecture](docs/architecture.md)
- [benchmarks](docs/benchmarks.md)
- [roadmap](docs/roadmap.md)
- [daily progress and study notes](docs/)
- [search service and api](docs/day-08/operations.md)
- [browser search and query expansion](docs/day-09/progress.md)

## what's next?

less ram, better scaling under concurrency, incremental indexing and broader relevance evaluation. the million-document reference-ranking check and final release validation are still pending. the recovered benchmark scripts aren't guaranteed to be identical to the original linux versions.

not a replacement for a distributed search platform. just a single-machine search engine that turned into a slightly bigger project than planned.
