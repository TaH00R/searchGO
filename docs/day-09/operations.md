# Day 9 operations

From the repository root, build and launch (stop the old server first):

```powershell
go build -o bin/server.exe ./cmd/server
.\bin\server.exe -index data/index/ag-news.sgidx -addr 127.0.0.1:9090
```

Use http://127.0.0.1:9090. Port 8080 failed to bind on the development machine; no firewall changes are required. Embedded asset changes require a rebuild; use Ctrl+F5 if assets appear stale.

```powershell
Invoke-RestMethod 'http://127.0.0.1:9090/search?q=new+yor&k=10&mode=and'
Invoke-RestMethod 'http://127.0.0.1:9090/suggest?q=new+yor&k=5'
```

Search parameters: q, k, lang, mode, rank, strategy, exact_count. Suggestion parameters: q (up to 256 runes), k (1–10, default 5). Suggestions preserve the preceding query and complete the final token. Search responses include expansion groups and timings. Suggestion responses include query, suggestions and index-generation header. Explicit static routes preserve unknown-path 404 and disabled reload semantics.

## Final verification commands

```powershell
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./cmd/...
go test ./internal/query -run '^$' -bench . -benchmem -count=3
```

Final dedicated prefix/grouped/suggestion/asset tests were proposed in the conversation; confirm they compile and pass before marking them complete. For the browser, verify keyboard selection, escape, rapid edits, stale responses, compatible controls, empty results and safe links. Disable throttling during latency measurements. No remote exposure is recommended without a separate security review.
