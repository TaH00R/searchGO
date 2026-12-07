# SearchGO — repository architecture and refactor instructions

## Scope
Refactor the existing Go 1.26 module `search-engine` into a domain-oriented modular monolith. Preserve all current functionality, CLI contracts, index compatibility, performance and test coverage. This is a structural refactor, not a feature release. The target below is a desired architecture, not a claim that these packages already exist.

## Target layout

```text
cmd/{crawler,indexer,search,corpuscheck}/
internal/
  app/{crawl,index,search,corpuscheck}/
  crawl/
    engine/
    frontier/
    fetcher/
    robots/
    sitemap/
    parser/
  document/
    analysis/
  index/
    codec/{gob,sgidx}/
    postings/
  retrieval/
  persistence/
  corpus/
  dashboard/
    assets/{index.html,style.css,app.js}
  urlutil/
config/
docs/
  architecture.md
  roadmap.md
  benchmarks.md
  day-01/ ... day-07/
benchmarks/
  results/day-04/ ... day-07/
  profiles/
  README.md
scripts/
testdata/
data/
bin/
README.md
AGENTS.md
.gitignore
go.mod
go.sum
```

Use ordinary Go packages; directories with no real implementation need not be created. Keep tests and benchmark source adjacent to implementation. `testdata/` is for small deterministic shared fixtures, not full corpora. Preserve existing daily study/progress documentation. Do not create generic utils, common, interfaces, services or pkg directories.

## Package responsibilities and dependency rules

- `cmd/*`: flags, process entry, signal handling and delegation only; retain existing executable names, flags, output, defaults and exit codes. `internal/app/*` owns application wiring and operational coordination. Move crawler controls, locking, resume and dashboard wiring with their tests; retain lifecycle ownership and lock semantics.
- `internal/crawl/engine`: crawler orchestration, scheduler, workers, retry, traps, redirect, group commit, lifecycle, resume, discovery and metrics. Move existing frontier, fetcher, robots, sitemap and parser packages under `crawl/`, retaining their respective roles. Keep frontier memory and SQLite implementations in one package initially to avoid unnecessary interfaces; split only after evidence of a useful boundary. Preserve the current frontier-to-corpus dependency where necessary.
- `internal/document`: document model, extraction, processing and fingerprinting. `document/analysis`: tokenization, normalization, stemming, stopwords and analysis where independent; avoid an analysis-to-document import cycle by keeping the owning config/types in a dependency-neutral location or retaining coupled files until safe. Do not change tokenization, Unicode handling or deduplication.
- `internal/index`: inverted-index model, construction, postings access, document IDs, collection statistics and Boolean lookup. Keep existing storage-independent behavior. `index/postings`: standalone posting compression and varints only if a dependency-neutral posting type or a cycle-free dependency can be established. Keep shared types in their natural owner; avoid duplicate models.
- `internal/retrieval`: BM25, TF-IDF, scoring, top-K heap, iterators, DAAT, MaxScore, WAND, BlockMax, adaptive planning and ranked search execution. Move coupled methods on BM25Ranker together. Existing InvertedIndex methods cannot be moved into another package unchanged: migrate call sites to retrieval functions or local types, keeping an interim compatibility layer only where it does not create a cycle. Preserve deterministic score ordering and exact/approximate match count semantics. Provide narrow index accessors or read-only views rather than exposing mutable maps or adding per-query copies.
- `internal/index/codec/gob` and `internal/index/codec/sgidx`: existing GOB snapshot and SGIDX encoding/decoding respectively. SGIDX owns binary header, checksum, dictionary, documents, configuration, strings, limits, sizing, parallel/compact decoding, workers and reader/writer. Introduce safe index snapshot/reconstruction APIs or narrowly scoped ownership-transfer builders before extraction; do not export mutable state indiscriminately or add full-index copies. Existing methods with InvertedIndex receivers must become codec functions or be kept temporarily in index. Do not introduce index-to-codec dependencies. Keep the standalone C++ project out of scope.
- `internal/persistence`: format detection/resolution, auto loading, file save/load and atomic publishing; depends on codecs and index, never the reverse. Preserve .gob/.sgidx behavior, default format, extension conflicts, magic/version/checksums, limits and on-disk bytes where deterministic. Preserve existing legacy GOB decoding compatibility. Never regenerate old fixture indexes to hide incompatibility.
- `internal/corpus`: rename existing storage package; JSONL document storage, dedup, exclusive access and recovery. Do not combine with index persistence.
- `internal/dashboard`: HTTP server and embedded static assets. Extract current HTML/CSS/JS constants into real files using `go:embed` and preserve routes, token substitution, loopback binding, auth checks, content types, controls and telemetry behavior. Compiler directives are necessary despite the no-new-explanatory-comments preference.
- `internal/urlutil`: shared URL normalization/origin handling; no dependencies on higher layers.

Dependency direction: cmd -> app -> domain packages; retrieval and codecs -> index; persistence -> codecs/index; index -> document/corpus where needed; crawl engine -> crawl components/document/corpus; lower layers never import app/cmd. Verify actual imports and avoid cycles. If a proposed extraction would require breaking compatibility or copying large data, defer that extraction and document why; do not force the tree at the expense of correctness.

## Migration sequence
1. Inventory all Go files, imports, receiver methods, package-private test helpers, CLI defaults, fixture paths and existing ignored/tracked files. Capture git status, baseline test results and representative benchmarks; report pre-existing failures. Do not reset user changes.
2. Organize generated artifacts and docs. Move tracked benchmark text results into day directories; update links. Keep raw datasets, serialized indexes, databases and user files intact; never delete them. Preserve default `data/documents.jsonl`, `data/frontier.db`, `data/index/search.sgidx` and any other current default paths. Keep corpus benchmarks discoverable from new package locations (use explicit env/config or robust root resolution while retaining existing behavior). Do not silently skip tests that previously ran.
3. Move crawler-related packages and rename storage to corpus; update imports and tests. Extract app wiring without changing process behavior.
4. Extract dashboard assets and verify dashboard tests and exact route behavior.
5. Separate document analysis only after checking type ownership and test coupling.
6. Split index incrementally: first establish minimal access and reconstruction APIs, then isolate retrieval, then codecs/postings, then persistence. Move coupled tests with their implementation; use integration tests for cross-package contracts. Update all internal callers and benchmarks. No new ranking algorithms or binary format changes.
7. Update README, architecture docs, benchmark instructions, commands and all stale package/path references. Preserve historical results and clearly label them as historical. Add a concise migration map and validation report.

After every stage run gofmt on touched Go files and `go test ./...`; fix failures before proceeding. Keep each stage reviewable. Do not commit automatically unless asked.

## Repository hygiene
Remove the `AGENTS.md` ignore rule so this file can be tracked. Ignore generated `/bin/`, `/profiles/`, `/benchmarks/profiles/`, local data and lock files, coverage artifacts, executables and test binaries; preserve tracked source fixtures, config/seeds.example.txt and benchmark text results using precise patterns. Inspect git ls-files before modifying ignore rules; never use blanket git rm, git clean, reset or destructive data moves. If tracked generated files need untracking, report them and request approval if that would remove user-owned data. Do not add dependencies or change module path solely for this refactor.

## Validation and acceptance
Run from repository root:

```sh
go mod tidy
go test ./...
go vet ./...
go test -race ./...
go build ./cmd/...
go list -deps ./...
go test ./internal/... -run '^$' -bench . -benchmem
```

Full benchmark suite may require local datasets and substantial runtime; first run matched representative benchmarks from the original packages and new locations with identical corpus, flags, hardware, Go version and repeated counts. Compare ns/op, B/op, allocs/op, QPS, index load/build times and serialized size. Investigate reproducible regressions; do not claim speedups or enforce an invented threshold. Use benchstat if available. Race testing may require platform toolchain support; disclose unavailable checks. Run CLI smoke tests for crawler (local deterministic fixture), indexer, search and corpuscheck using temporary outputs; test both GOB and SGIDX, old index loading, cross-format ranking equivalence, exact counts, ordering, corrupt-input handling, recovery, locking and dashboard controls. Preserve all original tests, fuzz targets and benchmark cases; update package paths, not assertions to mask failures. Never overwrite existing corpus/index files during smoke tests.

## Deliverables
- Refactored repository with acyclic imports and no dead compatibility code unless explicitly justified.
- Updated architecture, README, benchmark documentation and gitignore.
- File move map; test/build/race/vet outcomes, performance comparison and any deferred changes or blockers.
- No changes to CLI behavior, data formats, ranking logic or unrelated features.
