# SearchGO architecture

SearchGO currently runs as a crawler on one machine. Its output is a JSONL file with one record per unique document. That file is the handoff to the planned index builder, so ranking experiments can reuse the same corpus.

## How a crawl runs

`cmd/crawler` accepts repeated `-seed` flags or a `-seed-file`. The normalized seeds define the allowed origins. An origin includes the scheme, host and port, so a link to another subdomain needs its own seed to come into scope.

1. **Schedule.** The coordinator in `internal/crawler/crawler.go` takes the first eligible URL from the frontier. It can skip past a busy origin to give another worker a job. Only one task per origin can be in flight. Each dispatched task reserves one slot against the document limit.
2. **Fetch.** A worker checks scope and robots.txt, waits for the origin's next request slot, then fetches the page. The shared HTTP client accepts successful HTML responses within the body limit. Redirects are disabled. A page response of 429 or 503, or a failure to load robots rules, blocks that origin for the rest of the run.
3. **Parse.** The worker extracts the title, description, text and links from the HTML. It resolves relative links against the page URL and sends the normalized links and any document back through the results channel.
4. **Store and discover.** The coordinator schedules eligible links, including links from empty or duplicate pages. Storage assigns an ID and writes a record only when the text hash is new. A task that produces no new document frees its reserved slot.

The frontier remembers each normalized URL for the whole run. The discovery limit caps that set, including URLs already processed. The worker count and bounded channels limit concurrent work. The CLI defaults to eight workers, 100 stored documents, 1,000 attempts, a maximum depth of three and 50,000 discovered URLs.

## Request pacing and shutdown

`robots.go` keeps rules and request timing per origin. Requests for robots.txt share the origin's pacing budget with page requests. The CLI defaults to a two-second interval, and a longer applicable crawl delay takes precedence. A missing robots.txt (404 or 410) allows crawling with the configured delay.

Ctrl+C cancels HTTP requests and pacing waits. The coordinator closes the jobs channel, waits for workers to exit and processes buffered results during graceful shutdown. It counts outstanding tasks that returned no result as cancelled, flushes storage and returns the final statistics.

## Corpus format

The default output is `data/documents.jsonl`. Starting a crawl truncates the selected output file. The frontier, seen URLs and known content hashes live in memory for the duration of the run.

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

## Testing and benchmarks

Run `go test ./...` for the crawler and CLI tests. The integration suite uses local servers to exercise cycles, duplicate content, scope boundaries, HTTP failures, cancellation and repeated crawls. Use `go test -race ./...` to check concurrent access.

The crawler benchmarks use 64 local origins with 32 pages each. They compare 1, 8, 16, 32 and 64 workers on the same 2,048 pages. One fixture responds immediately and the other adds 10 ms of latency. To run both with allocation reporting:

```sh
go test ./internal/crawler -run '^$' -bench BenchmarkCrawler -benchmem
```

The [roadmap](roadmap.md) tracks resumable crawling, indexing, ranking and release measurements.
