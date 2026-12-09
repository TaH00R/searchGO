# SearchGO benchmarks

Run from the repository root. Corpus benchmarks use the existing `data/index/ag-news.gob` fixture by default. Set `SEARCH_BENCH_INDEX` to an absolute path to select another GOB snapshot. Keep the Go version, CPU and corpus fixed when comparing runs.

```powershell
go test ./internal/... -run '^$' -bench . -benchmem
go test ./internal/retrieval -run '^$' -bench '^BenchmarkCorpusEndToEnd$' -benchmem -count=5
go test ./internal/index/codec/sgidx -run '^$' -bench '^BenchmarkCorpusStorageFormats$' -benchmem -count=5
go test ./internal/persistence -run '^$' -bench '^BenchmarkCorpusFilesystemStorage$' -benchmem -count=5
```

Historical raw logs are grouped in [Day 4](results/day-04), [Day 5](results/day-05), [Day 6](results/day-06) and [Day 7](results/day-07). The measured refactor runs are [before](results/refactor-before.txt) and [after](results/refactor-after.txt). See the [benchmark ledger](../docs/benchmarks.md) and the [refactor comparison](../docs/refactor.md).

Use `benchmarks/profiles/` for generated profiles and give new runs unique filenames to preserve the existing historical profiles.


## Final benchmark extension

See [Linux competitive results](../docs/day-10/linux-benchmarks.md), [Wikipedia scalability](../docs/day-10/scalability.md) and [release limitations](../docs/day-10/limitations.md). These are historical measurements; final release validation remains pending.
