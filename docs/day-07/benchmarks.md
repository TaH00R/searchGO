# Day 7 — Performance Benchmark Report

These results are historical. The reproduction commands use the current package paths.

## 1. Test Environment

| Property | Value |
|---|---|
| Project | SearchGO |
| Storage format | SGIDX v1 |
| Operating system | Windows |
| Architecture | AMD64 |
| CPU | Intel Core i5-13420H |
| Logical processors | 12 |
| Corpus | AG News |
| Documents | 60,000 |
| Vocabulary | 48,514 |
| Postings | 1,973,542 |
| Benchmark repetitions | 5 for reported final medians |

Unless explicitly indicated otherwise, reported final benchmark timings are medians of five Go benchmark runs.

Each benchmark run reports an average operation duration. These medians are not individual-operation latency percentiles.

## 2. Serialized Index Size

| Format | Bytes | MiB | Bytes/document |
|---|---:|---:|---:|
| GOB | 17,063,207 | 16.273 | 284.4 |
| SGIDX | 7,608,119 | 7.256 | 126.8 |

- Bytes saved: 9,455,088.
- Storage reduction: 55.41%.
- GOB-to-SGIDX size ratio: approximately 2.24×.

## 3. Final In-Memory Storage Benchmarks

| Operation | GOB | SGIDX | Speedup |
|---|---:|---:|---:|
| Save | 81.094 ms | 39.428 ms | 2.06× |
| Load | 82.119 ms | 11.137 ms | 7.37× |
| Marshal | — | 39.217 ms | — |
| Unmarshal | — | 9.893 ms | — |

### Allocation Comparison

| Operation | GOB | SGIDX |
|---|---:|---:|
| Save allocations/op | 97,092 | 4 |
| Save bytes/op | 104,578,272 | 10,330,136 |
| Load allocations/op | 254,421 | 160 |
| Load bytes/op | 71,262,628 | 34,157,667 |
| Unmarshal allocations/op | — | 156 |
| Unmarshal bytes/op | — | 26,546,699 |

Allocated bytes represent cumulative allocations during an operation, not peak or retained memory usage.

## 4. Direct SGIDX Loading Runs

### Reader-Based Loading

| Run | Latency |
|---:|---:|
| 1 | 11.421326 ms |
| 2 | 11.137137 ms |
| 3 | 11.009537 ms |
| 4 | 11.117711 ms |
| 5 | 11.622527 ms |

Median: 11.137137 ms.

### Direct Unmarshalling

| Run | Latency |
|---:|---:|
| 1 | 9.958852 ms |
| 2 | 9.836436 ms |
| 3 | 9.892526 ms |
| 4 | 9.786771 ms |
| 5 | 9.900731 ms |

Median: 9.892526 ms.

Approximate throughput: 6.06 million documents reconstructed per second.

## 5. Filesystem Storage Benchmarks

| Operation | GOB | SGIDX | Speedup |
|---|---:|---:|---:|
| Load | 140.611 ms | 16.564 ms | 8.49× |
| Save | 152.299 ms | 60.202 ms | 2.53× |

Filesystem saves include temporary-file creation, serialization, writing, synchronization, closing and rename.

Filesystem loads include opening, format detection, reading, reconstruction and closing.

### SGIDX Filesystem Loading Runs

| Run | Latency |
|---:|---:|
| 1 | 12.674723 ms |
| 2 | 12.540079 ms |
| 3 | 16.563508 ms |
| 4 | 17.453358 ms |
| 5 | 18.139384 ms |

Median: 16.563508 ms.

All five benchmark-run averages were below the original 20 ms target.

Repeated filesystem loads generally benefit from the operating system's page cache. These measurements do not establish cold-storage performance.

### Filesystem Allocation Comparison

| Operation | GOB | SGIDX |
|---|---:|---:|
| Load allocations/op | 254,430 | 166 |
| Save allocations/op | 97,106 | 16 |
| Load memory/op | 67.97 MiB | 32.58 MiB |
| Save memory/op | 99.74 MiB | 9.85 MiB |

## 6. Postings Compression

| Metric | Result |
|---|---:|
| Raw postings size | 15.06 MiB |
| Compressed postings size | 4.376 MiB |
| Compression ratio | 3.441× |
| Storage reduction | 70.94% |
| Bytes per posting | 2.325 |
| Encoded postings bytes | 4,588,533 |

### Integer Distribution

| Encoded bytes | Document gaps | Frequencies |
|---:|---:|---:|
| 1 | 1,364,819 | 1,973,542 |
| 2 | 575,997 | 0 |
| 3 | 32,726 | 0 |
| 4 | 0 | 0 |
| 5 | 0 | 0 |

The fused two-byte posting fast path applies to 69.16% of the tested postings.

## 7. Varint Codec Optimization

| Operation | Previous | Optimized |
|---|---:|---:|
| uint32 decoding | 5.264 ns | 2.851 ns |
| Postings decoding with reused buffers | 15.053 ms | 8.122 ms |
| Postings decoding with individual allocations | 17.559 ms | 10.569 ms |

The specialized uint32 decoder improved the measured primitive decoding speed by approximately 1.85×.

Postings codec benchmarks are distinct from complete postings reconstruction benchmarks, which additionally allocate arenas and construct maps.

## 8. Parallel Reconstruction

Initial parallel decoder benchmark:

| Workers | Median latency |
|---:|---:|
| 1 | 39.881 ms |
| 2 | 20.462 ms |
| 4 | 9.507 ms |
| 6 | 8.520 ms |
| 8 | 7.955 ms |
| 12 | 7.771 ms |

The observed speedup from one to twelve workers was approximately 5.13×.

The sequential baseline exhibited substantial run-to-run variation.

### Compact Decoder Comparison

| Workers | Original planner | Compact planner |
|---:|---:|---:|
| 4 | 10.957 ms | 7.719 ms |
| 6 | 7.357 ms | 7.068 ms |
| 8 | 10.161 ms | 7.974 ms |
| 12 | 8.262 ms | 8.724 ms |

The compact implementation consistently reduced temporary memory usage, but did not improve latency for every worker configuration.

Automatic decoding remains capped at eight workers.

### Planning Benchmark

| Metric | Original | Compact |
|---|---:|---:|
| Median planning latency | 1.055114 ms | 0.512093 ms |
| Bytes allocated/op | 1,556,608 | 256 |
| Allocations/op | 2 | 1 |

Results:

- Planning speedup: approximately 2.06×.
- Planning memory reduction: 99.984%.
- Auxiliary space complexity: O(T) to O(W).

## 9. String Arena Optimization

| Component | Initial allocations | Final allocations |
|---|---:|---:|
| Document decoding | 60,001 | 2 |
| Dictionary decoding | 78,448 | 3 |

The dictionary occupies 325,288 serialized bytes.

Average dictionary storage is approximately 6.705 bytes per term.

Measured front-coding prefix payload reduction: 64.21%.

## 10. Writer Optimization

| Metric | Before exact-capacity writer | After |
|---|---:|---:|
| Allocations | 67 | 4 |
| Allocated bytes | Approximately 25.21 MB | 10.33 MB |
| Allocated memory | 24.04 MiB | 9.85 MiB |
| Save latency | 40.514 ms | 39.428 ms |

The main writer improvement is reduced memory allocation rather than a substantial latency reduction.

## 11. CLI Integration Measurements

Query: `new york`

Configuration:

- Ranking: BM25.
- Mode: AND.
- Retrieval strategy: automatic.
- Selected strategy: DAAT.
- Top-K: 10.

| Metric | GOB | SGIDX |
|---|---:|---:|
| Index load | 94.8052 ms | 16.5991 ms |
| Initialization | 29.8161 ms | 23.6760 ms |
| Total internal latency | 124.6213 ms | 40.2751 ms |
| Matches | 3,109 | 3,109 |
| Documents scored | 3,109 | 3,109 |

These are individual CLI observations, not medians.

Both implementations returned identical top-ten document IDs and displayed scores.

The measured total internal latency decreased by approximately 67.68%.

The internal timer excludes process startup, option validation and terminal output.

## 12. Warm Query Performance

Indexes and ranking structures are initialized before the timed benchmark loop.

| Query | GOB median | SGIDX median | SGIDX queries/sec |
|---|---:|---:|---:|
| New York | 103.530 µs | 84.859 µs | 11,784 |
| Artificial intelligence | 4.169 µs | 4.780 µs | 209,208 |
| Stock market | 21.196 µs | 35.424 µs | 28,230 |
| Market | 7.939 µs | 7.846 µs | 127,453 |
| New York stock exchange | 141.952 µs | 139.859 µs | 7,150 |
| Nonexistent term | 415.3 ns | 265.0 ns | 3,773,306 |

### Per-Query Allocations

| Query | Bytes/op | Allocations/op |
|---|---:|---:|
| New York | 536 | 8 |
| Artificial intelligence | 536 | 7 |
| Stock market | 520 | 7 |
| Market | 472 | 7 |
| New York stock exchange | 840 | 10 |
| Nonexistent term | 96 | 2 |

These benchmarks measure sequential engine operations, including query analysis and ranking.

They do not measure concurrent HTTP requests, network overhead, JSON serialization or browser rendering.

SGIDX does not consistently outperform GOB during warm retrieval. Both reconstruct equivalent index structures.

## 13. Initialization Benchmarks

| Component | Median latency | Bytes/op | Allocations/op |
|---|---:|---:|---:|
| Document processor | 4.225 µs | 4,752 | 80 |
| BM25 ranker | 186.083 µs | 483,392 | 2 |
| Adaptive ranker | 22.078 ms | 8,907,082 | 48,791 |
| Complete initialization | 27.726 ms | 9,395,227 | 48,873 |

Complete initialization showed notable timing variability, including an outlying benchmark run exceeding 67 milliseconds.

## 14. CPU Profiling

### Storage Reconstruction

| Function | CPU measurement |
|---|---:|
| decodePostingsInto | 32.46% flat |
| encoding/binary.Uvarint | 19.79% flat |
| decodeUint32 | 13.11% flat |
| decodePostingsInto | 64.52% cumulative |

This profile motivated specialized integer decoding and fused postings reconstruction.

### Ranking Initialization

| Function | CPU measurement |
|---|---:|
| BM25Ranker.scorePosting | 28.39% flat |
| NewBlockMaxRanker | 15.19% flat |
| Map control matching | 9.81% flat |
| Map hashing | 7.24% flat |
| NewBlockMaxRanker | 86.92% cumulative |

The dominant remaining startup bottleneck is construction of Block-Max ranking metadata.

Flat and cumulative CPU percentages describe different measurements and must not be added together.

## 15. Correctness Results

| Metric | Result |
|---|---:|
| Ranking queries | 19 |
| Total configurations | 1,368 |
| Successful comparisons | 855 |
| Matching rejected configurations | 513 |
| Observed ranking mismatches | 0 |
| Observed floating-point score mismatches | 0 |
| Index package statement coverage | 96.8% |

Full repository tests, race detection and static analysis passed.

Multiple fuzzing campaigns completed without reported failures. Some full-payload fuzzing sessions stopped increasing their execution counters before the time limit; those passes do not establish exhaustive coverage.

## 16. Reproduction Commands

Run from the repository root.

### Build and Test

```powershell
go test ./... -count=1
go test -race ./internal/index/... ./internal/persistence ./internal/retrieval -count=1
go vet ./...
go test ./internal/index/... ./internal/persistence ./internal/retrieval -cover
```

### In-Memory Storage

```powershell
go test ./internal/index/codec/sgidx -run '^$' -bench '^BenchmarkCorpusStorageFormats$' -benchmem -count=5
```

### Filesystem Storage

```powershell
go test ./internal/persistence -run '^$' -bench '^BenchmarkCorpusFilesystemStorage$' -benchmem -count=5
```

### Ranking Equivalence

```powershell
go test ./internal/persistence -run '^TestCorpusPersistenceRankingEquivalence$' -v
```

### Warm Search

```powershell
go test ./internal/persistence -run '^$' -bench '^BenchmarkCorpusPersistenceWarmSearch$' -benchmem -count=5
```

### Initialization

```powershell
go test ./internal/retrieval -run '^$' -bench '^BenchmarkCorpusInitialization$' -benchmem -count=5
```

### Initialization CPU Profile

```powershell
go test ./internal/retrieval -run '^$' -bench '^BenchmarkCorpusInitialization/Complete$' -benchtime=5s -cpuprofile benchmarks/profiles/refactor-initialization-cpu.prof -o benchmarks/profiles/index-init.test.exe

go tool pprof -top benchmarks/profiles/index-init.test.exe benchmarks/profiles/refactor-initialization-cpu.prof
```

## 17. Benchmark Log Inventory

- `benchmarks/results/day-07/day7-parallel-postings.txt`
- `benchmarks/results/day-07/day7-adaptive-loading.txt`
- `benchmarks/results/day-07/day7-storage-parallel.txt`
- `benchmarks/results/day-07/day7-fast-postings-codec.txt`
- `benchmarks/results/day-07/day7-fast-parallel.txt`
- `benchmarks/results/day-07/day7-fast-storage.txt`
- `benchmarks/results/day-07/day7-compact-planning.txt`
- `benchmarks/results/day-07/day7-compact-postings.txt`
- `benchmarks/results/day-07/day7-storage-final.txt`
- `benchmarks/results/day-07/day7-filesystem-storage.txt`
- `benchmarks/results/day-07/day7-ranking-equivalence.txt`
- `benchmarks/results/day-07/day7-initialization.txt`
- `benchmarks/results/day-07/day7-warm-search.txt`

## 18. Conclusion

SGIDX achieved the primary index-loading objective.

The final implementation offers:

- 55.41% smaller serialized indexes.
- 7.37× faster in-memory reader loading.
- 8.49× faster warm-cache filesystem loading.
- Approximately 99.996% fewer serialization allocations.
- Bit-exact ranking equivalence across successful tested BM25 configurations.

These results demonstrate improvement over SearchGO's previous GOB implementation. They do not yet establish superiority over external search engines.
