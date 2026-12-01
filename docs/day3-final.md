# Day 3.9 — final crawler validation

## Changes

HTTP 301, 302, 303, 307 and 308 responses are now recorded as redirect outcomes. The fetcher still does not automatically follow redirects. The worker resolves and normalizes Location, rejects malformed or out-of-scope destinations, and the coordinator discovers the destination at the source depth before completing the source. Destinations use the existing deduplication, trap rules, origin budgets, robots checks and pacing. Redirects are not stored as documents. Repeated normalized URLs terminate cycles; distinct chains are bounded by global limits, not a separate hop counter. Existing failed redirect tasks in old databases are not reopened. The redirected counter describes accepted redirect responses, not guaranteed destination downloads.

Dashboard defaults to an automatically assigned loopback port and binds before creating any corpus files. The final dashboard snapshot is available for three seconds by default (`-dashboard-hold 3s`); the browser stops polling once it receives Finished. A browser that misses this window still shows a disconnect. The hold occurs before process teardown, so corpus locks remain held during this interval. Use `-dashboard-hold 0s` for immediate shutdown. Terminal output remains the authority on cleanup errors and exit status.

## Verify on Go 1.26

```powershell
go test ./internal/crawler -run 'TestRedirect|TestResolveRedirect|TestCoordinatorMultiOrigin' -v -count=1
go test ./cmd/crawler -run 'TestAbruptProcessRecovery|TestDashboardBindFailureDoesNotCreateCorpus' -v -count=1 -timeout=60s
go test ./internal/parser ./cmd/corpuscheck -v -count=1
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build -o crawler.exe ./cmd/crawler
```

The subprocess recovery test uses a local HTTP fixture and temporary files. It kills the crawler after its first document is committed and the next request is in progress, then resumes and checks that the interrupted task is recovered and the two-document JSONL is intact. It does not simulate a power failure or every possible crash boundary. Existing fault-injection and storage-repair tests cover additional boundaries.

## Collect 10,000 documents

Copy `config/seeds.example.txt` to `config/seeds.txt` and add URLs for multiple sites for which you have permission and whose robots.txt and terms allow this crawl. Prefer a corpus with adequate text content, stable URL structure and sufficient permitted pages. Do not treat the example addresses as a corpus. Review limits for each origin, use an identifiable User-Agent with a real contact URL or address, and keep the configured delay conservative. Robots rules are enforced by the crawler; permission, terms and redistribution rights still require review by the operator.

```powershell
.\crawler.exe -seed-file config/seeds.txt -frontier sqlite -frontier-db data/corpus10k.db -output data/corpus10k.jsonl -limit 10000 -attempts 100000 -frontier-limit 100000 -depth 8 -workers 8 -delay 2s -sitemaps -interactive -dashboard
```

Use new paths for the first run. Keep the same seeds, database, output and fingerprint-affecting policies for resume; add `-resume` to the command. The document and attempt limits are separate. The target is a cap, not a guarantee. If the permitted frontier is exhausted, plan a new corpus with suitable seeds rather than modifying the persisted fingerprint or deleting existing data. Multiple independent origins can overlap requests, but do not reduce the per-origin delay to hit a deadline.

After the crawler exits (and its files are closed), run:

```powershell
go run ./cmd/corpuscheck -input data/corpus10k.jsonl -min 10000
```

The read-only validator checks JSONL integrity, contiguous IDs, normalized URLs, content hashes, unique URLs/content, complete newline-terminated records and the minimum size. It does not verify topical relevance, near duplicates, redistribution rights, or SQLite acknowledgements independently. Manually sample titles and text for quality. Retain the terminal report and seed list with benchmark notes.

## Remaining validation

Day 3.8 was reported passing full tests, race checks and vet on the user's Windows system. Day 3.9 source changes require fresh full verification on Go 1.26. The delivery environment has Go 1.23.2; dependency/toolchain versions were retained. A 10,000-document crawl has not been performed. Manual browser controls, large-frontier performance, 32-worker degradation and full managed-corpus throughput remain limitations. Initial sitemap discovery is not independently pausable. Do not claim production readiness or 50,000 indexed documents from local crawler benchmarks.

Isolated verification in a temporary Go 1.23.2 module: fetcher, dashboard, sitemap, storage, URL utilities, corpuscheck and redirect resolution tests passed with the race detector; Go vet passed for the first six packages and the dashboard JavaScript passed Node syntax validation. The full delivered Go 1.26 module, including parser, redirect integration and subprocess crash/bind tests, could not be compiled here.
