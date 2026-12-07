# SearchGO

SearchGO crawls and indexes documents locally. The Day 7 SGIDX measurements include a roughly 13 ms local search on a 60,000-document index.

The project goal is to search 50,000 documents from a browser in under 20 ms.

## Build and test

Run from the repository root with Go 1.26 or later. The race check requires cgo and a C compiler.

```powershell
go build ./cmd/...
go build -o bin/crawler.exe ./cmd/crawler
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
& ./bin/crawler.exe -h
```

## Run a crawl

Use `-seed` once per starting URL or pass a file with `-seed-file`. Seed origins define crawl scope.

```powershell
& ./bin/crawler.exe -seed https://example.com/ -output data/example-memory.jsonl
```

The memory backend is the default and overwrites its output. For a fresh SQLite crawl, choose unused paths for both the database and the corpus.

```powershell
& ./bin/crawler.exe -seed https://example.com/ -frontier sqlite -frontier-db data/example.db -output data/example.jsonl
```

Resume with the same seed, database, output path, and crawl configuration.

```powershell
& ./bin/crawler.exe -seed https://example.com/ -frontier sqlite -frontier-db data/example.db -output data/example.jsonl -resume
```

See the [architecture](docs/architecture.md), [benchmark commands and results](docs/benchmarks.md), and [roadmap](docs/roadmap.md).

## Interactive controls and dashboard

Both interfaces are optional and can run together. Use a permitted seed with enough discoverable pages to observe a running crawl. Choose unused corpus paths for a new SQLite session.

```powershell
& ./bin/crawler.exe -seed https://example.com/ -frontier sqlite -frontier-db data/dashboard.db -output data/dashboard.jsonl -limit 100 -workers 8 -interactive -dashboard
```

Open the dashboard URL printed by the crawler. The monitor shows corpus progress, session throughput, recent storage-rate samples, task outcomes, retries, policy rejections, sitemap counts, bytes and elapsed time. Pause, resume and stop are available from the browser or terminal. Type `help` for the terminal command list. Use `-dashboard-port 0` for a free port or select another port explicitly.

Pause drains active page requests and synchronizes storage. Resume continues the same session; `-resume` restarts a stopped SQLite session using its existing corpus and frontier. Stop uses the existing cancellation and cleanup path. The dashboard closes when the crawl exits; the terminal prints the final report. A blocked terminal input read does not prevent the standalone process from exiting.

On Linux, build with `go build -o bin/crawler ./cmd/crawler` and use `./bin/crawler` in place of `& ./bin/crawler.exe`.

See [dashboard routes and controls](docs/architecture.md#dashboard).


## Build and query an index

Use the corpus checker to inspect complete JSONL records and confirm a minimum document count. The indexer defaults to `data/documents.jsonl` and writes `data/index/search.sgidx`. Choose unused output paths for trial runs.

```powershell
go run ./cmd/corpuscheck -input data/example.jsonl -min 1
go run ./cmd/indexer -input data/example.jsonl -output data/index/example.sgidx
go run ./cmd/search -index data/index/example.sgidx -q 'search engine'
```

Use `-format gob` or a `.gob` output extension to write a GOB index. Search detects either format when loading. Its default index path is `data/index/search.sgidx`.

See the [repository move map and validation](docs/refactor.md) and [benchmark reproduction commands](benchmarks/README.md).
