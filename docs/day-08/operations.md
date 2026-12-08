# Day 8 — Local server and benchmark runbook

Run from the repository root in PowerShell. Keep the server running in a separate terminal.

```powershell
go build -o data/server.exe ./cmd/server
go build -o data/loadtest.exe ./cmd/loadtest
.\data\server.exe -index data/index/ag-news.sgidx -addr 127.0.0.1:9090 -max-concurrent-searches 64 -query-timeout 250ms
```

The capacity of 64 is a provisional recommendation from the final sweep. The code default remains 128. The sustained benchmark used the earlier server configuration; use 128 to reproduce that experiment.

## HTTP API
| Route | Meaning |
|---|---|
| GET /health | Process health |
| GET /ready | Snapshot availability |
| GET /stats | Document count, vocabulary, generation, loaded time |
| GET /metrics | Admission counters |
| GET /search | Ranked query |
| POST /admin/reload | Authenticated replacement of the configured index path, when enabled |

Search parameters: `q`, `lang`, `mode=and/or`, `rank=bm25/tfidf/boolean`, `strategy=auto/reference/daat/maxscore/wand/blockmax`, `exact_count=true/false`, `k`. Explicit pruning requires OR BM25 with non-required exact counts. A pruned result can return exact top-k without exact total match count. Default k=10, maximum 100, query size 4096 bytes. `X-Index-Generation` identifies the snapshot used.

```powershell
Invoke-RestMethod 'http://127.0.0.1:9090/stats' | ConvertTo-Json
curl.exe -i 'http://127.0.0.1:9090/search?q=new+york&k=10'
Invoke-RestMethod 'http://127.0.0.1:9090/metrics' | ConvertTo-Json
```

Reload is disabled unless `SEARCHGO_ADMIN_TOKEN` is set (minimum 32 bytes). Configure `-reload-index` before startup, and pass the token as `Authorization: Bearer ...` to POST /admin/reload; never commit a real token. Requests do not supply arbitrary file paths. Keep the service private/loopback until a deployment security review.

## Reproduce benchmarks
```powershell
New-Item -ItemType Directory -Force benchmarks/results/day-08/network
.\data\loadtest.exe -workers 64 -duration 120s -warmup 5s -output benchmarks/results/day-08/network/sustained-64.json
$workers = @(1,2,4,8,12,16,32,64,100,128,256)
foreach ($w in $workers) {
    Invoke-RestMethod 'http://127.0.0.1:9090/health' -ErrorAction Stop | Out-Null
    .\data\loadtest.exe -workers $w -duration 15s -warmup 3s -output "benchmarks/results/day-08/network/sweep-$w.json"
    if ($LASTEXITCODE -ne 0) { break }
    Start-Sleep -Seconds 3
}
foreach ($s in @('auto','daat','maxscore','wand','blockmax')) {
    .\data\loadtest.exe -workers 64 -duration 15s -warmup 3s -mode or -exact-count=false -strategy $s -output "benchmarks/results/day-08/network/strategy-$s.json"
    if ($LASTEXITCODE -ne 0) { break }
    Start-Sleep -Seconds 3
}
foreach ($r in @('bm25','tfidf','boolean')) {
    .\data\loadtest.exe -workers 64 -duration 15s -warmup 3s -rank $r -output "benchmarks/results/day-08/network/rank-$r.json"
    if ($LASTEXITCODE -ne 0) { break }
    Start-Sleep -Seconds 3
}
```

For capacity testing restart the server separately with each of 8,12,16,32,64,128,256 permits; use 100 workers, 15s duration and 3s warmup. Save JSON reports and metrics separately. Do not run competing benchmark servers on the same port. If connection refused, check server health first. If bind fails, stop the intended old instance or use another port and update `-url`.

## Validation
```powershell
go test ./... -count=1
go test -race ./internal/retrieval ./internal/app/search ./internal/app/server ./internal/app/loadtest -count=1
go vet ./...
go build ./cmd/...
go test ./internal/app/server -run '^$' -bench '^BenchmarkHTTPHandlerParallel$' -benchmem -count=5
```

The combined race command is a recommended reproduction check, not a claim it was run in precisely that form.
