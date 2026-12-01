# Local crawler dashboard — Days 3.7 and 3.8

## Running

From the repository root, with Go 1.26 or later:

```powershell
New-Item -ItemType Directory -Force bin
go build -o bin/crawler.exe ./cmd/crawler
& ./bin/crawler.exe -seed https://example.com/ -frontier sqlite -frontier-db data/dashboard.db -output data/dashboard.jsonl -limit 100 -workers 8 -interactive -dashboard -dashboard-port 0
```

Replace the example seed with a permitted website containing enough discoverable pages. The SQLite database and output must be unused paths for a fresh crawl. Open the URL printed in the terminal. `-dashboard-port 0` selects an available loopback port and avoids a port conflict. The listener binds before corpus initialization, so a bind failure no longer creates corpus files.

| Flag | Default | Purpose |
| --- | --- | --- |
| `-interactive` | false | Read commands from standard input |
| `-dashboard` | false | Start the local HTTP monitor |
| `-dashboard-port` | 0 | IPv4 loopback port; zero selects a free port |
| `-dashboard-hold` | 3s | Final snapshot availability before shutdown |

These flags do not change the persisted crawl configuration fingerprint. Existing noninteractive invocations remain valid. Dashboard polling is independent of `-progress`, including when terminal progress is disabled.

## Controls

- `pause`: request a graceful pause. A reserved batch may finish dispatching before the scheduler observes the request. The coordinator drains outstanding work, commits pending groups and synchronizes storage before publishing `paused`.
- `resume`: continue dispatching, or cancel a pending pause.
- `status`: print the lifecycle state in the terminal.
- `stop` (also `quit` or `exit`): cancel the run context and perform existing cleanup. Cancellation-only errors are treated as normal termination; unrelated joined errors still fail the CLI.
- `help`: display available terminal commands.

The dashboard exposes the same pause, resume and stop operations. It is not a new crawler instance and does not access frontier internals. A stopped SQLite session can be restarted with the same crawl configuration, database and output paths plus `-resume`. A stopped memory session cannot be recovered across processes.

## Implementation

- `internal/crawler/crawler.go`: a read-only `LiveStats()` method loads the session's existing atomic statistics; no additional database query is introduced per browser refresh.
- `cmd/crawler/controls.go`: terminal input and shared control dispatch.
- `cmd/crawler/dashboard.go`: adapter from crawler state and statistics to the HTTP snapshot.
- `internal/dashboard/server.go`: loopback HTTP server, JSON endpoints, request validation, bounded requests and shutdown.
- `internal/dashboard/assets.go`: self-contained HTML, CSS and JavaScript; no CDN, Node build or additional Go dependency.

The browser polls once per second. Session average throughput is unique session documents divided by wall-clock elapsed time, including pauses. The chart uses the change in the stored counter between browser samples and retains at most about 60 seconds of history. Recovered documents contribute to total corpus progress but not the current session's throughput. Atomic counters are individually synchronized; a live snapshot is not a transactional audit of every counter.

The server listens only on `127.0.0.1`. It checks the request Host and any Origin header. Mutating requests also require a random per-session control token supplied by the dashboard page. This protects against ordinary cross-origin browser requests and DNS rebinding through an unexpected Host. It is not a multi-user authenticated service. Do not expose it through a reverse proxy or public tunnel. Anyone with local access to the dashboard can control that crawl.

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/` | GET | Dashboard page |
| `/app.js` | GET | Browser logic |
| `/style.css` | GET | Styles |
| `/api/status` | GET | JSON metrics and lifecycle state |
| `/api/control` | POST | JSON `{"action":"pause"}`, `resume` or `stop`; requires `X-Control-Token` |

The HTTP server stays available for the configured final hold interval. On receipt of a finished snapshot, the browser retains it and stops polling. If it misses the snapshot, it displays a disconnected state. Consult the terminal for authoritative final counters. A short crawl can finish before the browser opens. Initial sitemap discovery does not yet independently pause. A blocked stdin read is intentionally not joined during standalone CLI shutdown.

## Verification

```powershell
go test ./cmd/crawler -run 'TestInteractiveControls|TestCancellationOnly' -v -count=1
go test ./internal/dashboard -v -count=1
go test ./internal/crawler -run '^TestLifecycle' -v -count=1 -timeout=60s
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build -o bin/crawler.exe ./cmd/crawler
```

`TestLifecycleManagedPauseStopResume` exercises a local HTTP fixture, managed SQLite storage, a paused state, stopping while paused, reopening the corpus, reconciliation and resuming the second page. It also checks the new live statistics API. The race detector requires a supported C compiler.

### Delivery verification status

The existing repository declares Go 1.26.0. The editing environment only had Go 1.23.2 and could not retrieve the required toolchain. The new standalone dashboard package passed its handler, loopback-server and race tests and Go vet using the available compiler. The CLI controls and cancellation classification tests also passed with the race detector and Go vet in an isolated temporary module containing the unchanged lifecycle controller and new control sources. JavaScript passed Node's syntax check. A browser smoke test could not run because the environment blocked localhost navigation. Full-repository compilation, integration tests (including the new managed-corpus test) and browser verification remain to be performed on Go 1.26. No dependency or toolchain version was changed in the delivered source.

Day 3.9 still needs actual forced-process-termination recovery tests, corpus collection and quality checks. Existing large-frontier scheduling and managed-corpus throughput limitations remain.

See [Day 3.9 validation](day3-final.md) for the current verification requirements.
