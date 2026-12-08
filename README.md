# SearchGO

a search engine built from scratch in go because apparently using an existing one wasn't complicated enough.

the goal is to search over 50,000 documents from a browser in under 20 ms. somewhere along the way, this turned into a much bigger project than i originally planned.

**current progress:** the search engine now has a concurrent http server, atomic index reloading, admission control and cooperative cancellation.

## how fast is it?

tested on my i5-13420h laptop with 60,000 ag news documents.

| metric | result |
|---|---:|
| indexed documents | 60,000 |
| unique terms | 48,514 |
| peak in-process throughput | 187,262 queries/s |
| peak error-free http throughput | 74,038 requests/s |
| sustained http throughput | 72,133 requests/s |
| sustained p95 latency | 1.681 ms |
| sustained p99 latency | 2.530 ms |
| concurrent clients tested | 256 |

processed 8.65 million requests over two minutes without a single failed request. my laptop survived, somehow.

these are localhost benchmarks with the server and load generator running on the same machine, using eight repeated queries. not claiming to have beaten google just yet.

more numbers and methodology in the [benchmark report](docs/day-08/benchmarks.md).

## what's implemented?

- concurrent web crawler with robots.txt support, retries and resumable crawling.
- interactive terminal controls and a live crawler dashboard.
- document extraction, tokenization, stemming and deduplication.
- inverted index with a custom binary storage format (sgidx).
- bm25, tf-idf and boolean ranking.
- daat, maxscore, wand and blockmax retrieval.
- adaptive query planner that decides which retrieval strategy to use.
- persistent http search service with atomic index replacement.
- bounded concurrency, query cancellation and configurable deadlines.
- custom load-testing tool written in go.

no external search engine doing the heavy lifting.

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

### search the index

```powershell
go run ./cmd/search -index data/index/search.sgidx -q "search engine"
```

### start the server

```powershell
go run ./cmd/server -index data/index/search.sgidx -addr 127.0.0.1:9090 -max-concurrent-searches 64
```

and from another terminal:

```powershell
curl.exe "http://127.0.0.1:9090/search?q=search+engine"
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
- [ ] day 9 — give the engine an actual face
- [ ] day 10 — optimization, comparative benchmarks and release

## documentation

i'm documenting the entire process, including what worked, what didn't, and the occasional optimization that somehow made everything slower.

- [architecture](docs/architecture.md)
- [benchmarks](docs/benchmarks.md)
- [roadmap](docs/roadmap.md)
- [daily progress and study notes](docs/)
- [search service and api](docs/day-08/operations.md)

## what's next?

a proper search interface, better query planning, larger datasets and fair comparisons against existing search engines.

still a work in progress. there's plenty left to optimize, plenty left to learn, and probably a few bugs waiting to ruin my evening.