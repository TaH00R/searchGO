# Day 4 optimization candidate

Based on the Windows i5-13420H baseline and default CPU/allocation-object profiles. Existing storage format, legacy deduplication, recovery and public processing APIs are retained. No dependency or Go version changes.

- Whitespace: return canonical strings directly; collapse other whitespace by copying contiguous original byte spans. Preserve malformed bytes in the whitespace helper.
- Normalizer and fingerprint: bypass Unicode transformation for ASCII only, retaining original Unicode behavior.
- Extractor: reuse selected candidate content rather than extracting it again.
- Tokenizer: ASCII classification and bounded lazy initial slice capacity (heuristic, capped at 1024).
- Analyzer: compact its privately owned token slice in place for stop words; public filter still preserves input.
- Stemmer: per-call cache for batches of at least 32 tokens; at most 256 entries; no global mutable state.
- Processor/worker: metadata-only node API avoids discarded frequency maps; full analysis APIs remain available. TrimSpace replaces allocating empty-content check.

The cache and capacity heuristics are provisional; diverse vocabulary and sparse tokens may show different tradeoffs. No parser replacement, unsafe string conversions or shared scratch buffers. Canonical fingerprint is not the authoritative persistent deduplication key. Existing corpus should not be mixed with differently extracted records without a migration policy.

## Validation on Windows PowerShell

```powershell
go fmt ./...
go vet ./...
go test ./... -count=1
go test ./... -race -count=1
New-Item -ItemType Directory -Force benchmarks,profiles
$coverage = Join-Path $PWD.Path 'profiles\day4-optimized-coverage.out'
go test ./internal/document "-coverprofile=$coverage" -count=1
go tool cover "-func=$coverage"
foreach ($f in @('FuzzWhitespaceEquivalence','FuzzNormalizerEquivalence','FuzzTokenizer','FuzzFingerprintEquivalence')) {
    go test ./internal/document '-run=^$' "-fuzz=^${f}$" '-fuzztime=30s'
    if ($LASTEXITCODE -ne 0) { throw "Fuzz test failed: $f" }
}
go test ./internal/document '-run=^$' '-bench=^Benchmark(Analyzer|Normalizer|Tokenizer|Stemmer|Fingerprint|Whitespace)' -benchmem -count=3 '-benchtime=1s' | Tee-Object benchmarks/day4-components-optimized.txt
go test ./internal/document '-run=^$' '-bench=^BenchmarkProcessor(Parallel|ExistingDocument|NodeMetadata)?$' -benchmem -count=3 '-benchtime=1s' | Tee-Object benchmarks/day4-processor-optimized.txt
go test ./internal/document '-run=^$' '-bench=^BenchmarkProcessorCorpus50K$' -benchmem -count=3 '-benchtime=1x' | Tee-Object benchmarks/day4-corpus-optimized.txt
```

Compare against saved baselines, with identical workloads and power settings. The 50k benchmark measures extracted text processing, not end-to-end crawling or indexing. Full project tests were blocked in the packaging environment by Go 1.26.0 requirement (installed Go 1.23.2, dependency/toolchain network unavailable). Standalone whitespace differential test against the original implementation passed 100,000 deterministic random byte strings plus targeted whitespace inputs. No measured project-wide speedup is claimed yet.
