# SearchGO refactor

## File move map

| Previous location | Current location |
|---|---|
| `cmd/crawler/{controls,crawl_lock,dashboard,frontier,resume}.go` and orchestration in `main.go` | `internal/app/crawl/`. The crawler command retains flags, signal handling and process-level crash tests |
| Operational code in `cmd/{indexer,search,corpuscheck}/main.go` | `internal/app/{index,search,corpuscheck}/run.go` |
| `internal/crawler/` | `internal/crawl/engine/` |
| `internal/{frontier,fetcher,robots,sitemap,parser}/` | Corresponding packages under `internal/crawl/` |
| `internal/storage/` | `internal/corpus/` |
| Dashboard constants in `internal/dashboard/assets.go` | Embedded files in `internal/dashboard/assets/` with LF checkout rules |
| Analyzer, tokenizer, normalizer, stemmer, stopwords and whitespace handling in `internal/document/` | `internal/document/analysis/` |
| Rankers, scoring, heap, iterators, planner and ranked execution in `internal/index/` | `internal/retrieval/` |
| `internal/index/codec.go` and `binary_*.go` | `internal/index/codec/gob/` and `internal/index/codec/sgidx/`, respectively |
| Posting compression and varints in `internal/index/` | `internal/index/postings/` |
| `internal/index/persistence*.go` | `internal/persistence/` |
| `benchmarks/day{4,5,6,7}-*.txt` | `benchmarks/results/day-0{4,5,6,7}/` |

Tests and benchmark source moved with their implementation. Shared index test fixtures locate the repository root for the default AG News snapshot. A relative `SEARCH_BENCH_INDEX` override continues to resolve from `internal/index/`. The index package retains the posting and document wire types, construction, statistics and Boolean lookup.

The refactor preserved 557 test functions, 22 fuzz targets, 72 benchmark functions and all 50 historical benchmark logs. The working copy's existing README edit was carried forward as a historical observation. Existing corpus and index files were kept intact.

The ignore rules apply to newly generated files. Previously tracked corpora, indexes, executables, coverage files, profiles and local seeds remain tracked in this refactor. The example seed list remains available to track.

## Validation

The starting `go test ./...` passed. The corpus, crawler and app move, asset extraction, document analysis separation, index accessors, retrieval move, and codec and persistence split each passed `go test ./...` before proceeding.


| Check | Outcome |
|---|---|
| `go mod tidy` | Passed after allowing access to the Go module cache. `go.mod` and `go.sum` stayed unchanged |
| `go test ./... -count=1` and `go vet ./...` | Passed |
| `go test -race ./...` | Passed on Windows amd64 with cgo and GCC |
| `go build ./cmd/...` and `go list -deps ./...` | Passed. The project import graph was also checked for the documented dependency direction |
| CLI smoke tests | All four help outputs matched the baseline. Local fixture checks passed for memory crawl, SQLite lock contention and resume, corpus validation, dashboard assets and pause/resume |
| Compatibility | Old and new executables loaded each other's output for both formats. Result IDs, scores, ordering and exact counts agreed. Existing AG News indexes loaded. SGIDX bytes matched on the multi-document fixture and GOB bytes matched on the single-term fixture |
| Failure paths | Corrupt SGIDX and GOB, format conflicts and incomplete corpus records were rejected. Existing tests covered abrupt process recovery, dashboard authentication and atomic publishing |
| `go test ./internal/... -run '^$' -bench . -benchmem` | Passed all 72 benchmark functions and 439 timed subcases at the default duration. A separate `-benchtime=1x` run also passed |

## Matched benchmarks

Go 1.27.1, Windows amd64, Intel Core i5-13420H. Each side used the same existing 60,000-document AG News GOB snapshot and the original benchmark workloads. The final comparison alternated the checkout order across three trials with `-p=1 -benchtime=300ms -benchmem`. Values are medians.

| Benchmark | ns/op before → after | B/op before → after | allocs/op before → after |
|---|---:|---:|---:|
| Small default document processing | 40,740 → 39,884 | 25,849 → 25,849 | 145 → 145 |
| Synthetic BM25 search | 411.3 → 350.5 | 328 → 328 | 6 → 6 |
| Corpus warm end-to-end search | 111,813 → 63,989 | 536 → 536 | 8 → 8 |
| GOB in-memory save | 100,100,633 → 101,934,367 | 104,579,965 → 104,578,304 | 97,094 → 97,093 |
| GOB in-memory load | 100,644,667 → 101,048,067 | 71,263,282 → 71,262,874 | 254,422 → 254,421 |
| SGIDX in-memory save | 55,842,400 → 49,748,643 | 10,330,142 → 10,330,142 | 4 → 4 |
| SGIDX in-memory load | 14,464,442 → 14,049,419 | 34,159,172 → 34,159,049 | 163 → 163 |
| SGIDX filesystem load | 28,743,767 → 16,493,990 | 34,163,596 → 34,164,867 | 167 → 170 |
| Full query initialization | 47,460,314 → 30,448,220 | 9,395,227 → 9,395,227 | 48,873 → 48,873 |

Warm end-to-end throughput measured 8,944 → 15,628 queries/sec. Serialized sizes stayed at 16.27 MiB for GOB and 7.256 MiB for SGIDX. Latency varied substantially across runs, including in unchanged algorithmic work. The small GOB save and load increases were within the spread of repeated runs. The matched measurements support allocation parity in the warm search path and show no reproducible latency regression across the selected cases. See the raw [before](../benchmarks/results/refactor-before.txt) and [after](../benchmarks/results/refactor-after.txt) logs.

A separate five-pair run timed index construction directly from the existing AG News JSONL input. Median build time was 628.18 ms before and 623.46 ms after. Median SGIDX publication took 68.12 ms before and 70.31 ms after. The rebuilt indexes each contained 60,000 documents and 48,514 terms and were byte-identical at 7,608,119 bytes.

Three alternating one-iteration trials also exercised the eight-worker crawler against the existing 2,048-page local fixture. Median memory crawl time was 91.09 ms before and 106.10 ms after. SQLite measured 2.739 s before and 2.844 s after. The observed ranges overlapped for both backends. File-by-file comparison confirmed identical crawler engine, component, and corpus implementation bodies after accounting for the package and import moves.
