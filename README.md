# SearchGO

SearchGO is a concurrent Go web crawler. It writes one JSONL record per unique document for the planned indexer. The project goal is to search 50,000 documents from a browser in under 20 ms.

## Build and test

Run from the repository root with Go 1.26 or later. The race check requires cgo and a C compiler.

```powershell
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
