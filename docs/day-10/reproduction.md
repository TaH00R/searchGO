# Reproduce Windows comparison

Use the tested base commit and the benchmark module as supplied, with Go 1.27.1 and Bleve v2.6.4. Preserve go.mod/go.sum, source hashes and environment logs. Verify the AG News checksum in benchmarks.md. The original experiment used Balanced power; record any changes and rerun both engines under the same configuration.

From PowerShell 5.1 in the repository root:

```powershell
go build ./cmd/...
$env:SEARCH_BENCH_INDEX = (Resolve-Path 'data/index/ag-news.gob').Path
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go test ./... '-coverprofile=benchmarks/results/day-10/coverage.out'
go tool cover '-func=benchmarks/results/day-10/coverage.out'
cd benchmarks/comparison/bleve
$env:SEARCH_BENCH_CORPUS = (Resolve-Path '../../../data/ag-news.jsonl').Path
go mod tidy
go test '-run=^TestComparisonCorrectness$' -v -count=1
go test '-run=^$' '-bench=^BenchmarkComparison$' -benchmem '-benchtime=2s' -count=5
powershell -ExecutionPolicy Bypass -File .\run-windows.ps1
powershell -ExecutionPolicy Bypass -File .\run-final-fixes.ps1
```

Create the results directory before coverage if missing. Stop on failures. Keep the nested module replacement `search-engine => ../../..`; remove the accidental replacement from root only after checking git diff. Commit benchmark source and preserve raw logs. Re-run the final fixes after the main suite; use QPC output instead of old latency output. The scripts and benchmark source are separate from this documentation package.


## Linux extension and recovery

Linux entry points are under `benchmarks/comparison/` (run-phase-a.sh, http/run.py and scalability/). Inspect their current usage and prerequisites before execution. Reconstructed scripts and lockfiles must be validated; historical archives and raw logs are evidence, not a guarantee of exact reruns. Keep the AG News and Wikipedia checksums separate. Do not overwrite historical results.

See [Linux results](linux-benchmarks.md) and [scalability](scalability.md).
