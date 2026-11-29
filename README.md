# Search Engine — Day 1

Sequential Go crawler with BFS, robots.txt checks, origin restrictions, request delays, exact text deduplication, and JSONL storage.

## Setup

Use Go 1.23 or newer. From this directory:

```sh
go mod tidy
go test ./... -v
go vet ./...
go build ./cmd/crawler
```

## Run

```sh
go run ./cmd/crawler -seed https://books.toscrape.com/ -limit 10 -depth 3 -delay 2s -output data/test.jsonl
go run ./cmd/crawler -seed https://books.toscrape.com/ -limit 100 -depth 3 -delay 2s -output data/documents.jsonl
```

Only crawl sites where permitted; the CLI limits requests to the seed origin and checks robots.txt. Use a descriptive agent and matching agent-token. Redirects are intentionally not followed. Output is overwritten on each run; the dataset contains extracted text, metadata and links, not raw HTML. Ctrl+C cancels page downloads but robots requests and sleeps may finish first. An incomplete crawl reports an error and preserves documents already accepted. The crawler is sequential and not resumable. Dependencies are pinned in go.mod; go mod tidy must retrieve them and generate go.sum. Full build/tests could not be executed in the packaging environment because dependency downloads were blocked by network access.
