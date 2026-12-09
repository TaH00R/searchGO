# SearchGO — 10-day roadmap

building a search engine from scratch in 10 days. sounded reasonable at the time.

the daily notes document what actually happened, and the [refactor report](refactor.md) covers the repository restructuring.

## the goal

build a single-machine search engine in go that can crawl, process, index and rank at least 50,000 unique documents, with a working browser interface and reproducible performance benchmarks.

the original target was browser search in under 20 ms. we hit 5.3 ms p99 on day 9 with 60,000 documents.

the bigger goal is to understand how search engines actually work, not just glue together existing libraries and call it a search engine.

## definition of done

- [x] 50,000+ unique indexed documents (60,000 ag news records).
- [x] concurrent crawler with robots.txt support and cancellation.
- [x] persistent inverted index and bm25 ranking.
- [x] working search cli.
- [x] advanced retrieval algorithms and adaptive query planning.
- [x] concurrent http search service.
- [x] working browser interface.
- [x] prefix matching and frequency-aware query expansion.
- [x] autocomplete with keyboard navigation and cancellation.
- [x] query execution inspector.
- [x] browser search under 20 ms (5.3 ms p99).
- [x] day 9 regression tests, race detector, vet and builds.
- [ ] final ui polish.
- [ ] real-world crawling and search experiment.
- [ ] final benchmarks and reproducibility checks.
- [ ] release v1.0.0.

## the 10-day build

| day | what we built | notes |
|---|---|---|
| 1 | basic web crawler | [progress](day-01/progress.md) · [study](day-01/study.md) |
| 2 | concurrent crawling | [progress](day-02/progress.md) · [study](day-02/study.md) |
| 3 | retries, scheduling and persistence | [progress](day-03/progress.md) · [study](day-03/study.md) |
| 4 | document processing and nlp | [progress](day-04/progress.md) · [study](day-04/study.md) |
| 5 | inverted index and ranked retrieval | [progress](day-05/progress.md) · [study](day-05/study.md) |
| 6 | daat, maxscore, wand, blockmax and adaptive planning | [progress](day-06/progress.md) · [study](day-06/study.md) |
| 7 | compressed binary index format (sgidx) | [progress](day-07/progress.md) · [benchmarks](day-07/benchmarks.md) |
| 8 | concurrent http server and load testing | [progress](day-08/progress.md) · [benchmarks](day-08/benchmarks.md) |
| 9 | browser search, prefix matching and autocomplete | [progress](day-09/progress.md) · [study](day-09/study.md) |
| 10 | polish, validation and release | pending |

## day 8 — making it survive

built a persistent http service with atomic index reloading, admission control, cooperative cancellation and configurable deadlines.

handled 8.65 million requests over two minutes without a failed request. the laptop was understandably concerned.

- sustained throughput: 72,133 requests/s.
- sustained p95: 1.681 ms.
- sustained p99: 2.530 ms.

some initialization and workload-specific latency targets still need separate verification.

[benchmark report](day-08/benchmarks.md)

## day 9 — giving it an actual face

built the browser interface using plain html, css and javascript, embedded directly into the go executable.

also implemented prefix matching, autocomplete, grouped boolean retrieval and a query execution inspector.

had a small incident where searching `new yor` ranked xerox above new york. frequency-aware expansion fixed that, bringing top-10 overlap with the intended query from 10% to 100% for this particular test.

### browser benchmark

| metric | result |
|---|---:|
| indexed documents | 60,000 |
| vocabulary | 48,514 |
| average latency | 3.461 ms |
| median latency | 3.3 ms |
| p95 latency | 4.7 ms |
| p99 latency | 5.3 ms |
| maximum latency | 6.6 ms |
| searches under 20 ms | 200/200 |
| failed searches | 0 |

measured across 200 sequential warm localhost queries, including exact and prefix searches. these are query-to-dom timings, not actual screen paint or remote network latency.

all final day 9 regression tests, race checks, vet checks and executable builds passed.

the original performance target has been demonstrated. somehow we're still on schedule.

[progress](day-09/progress.md) · [benchmarks](day-09/benchmarks.md) · [study](day-09/study.md)

## day 10 — ship it

the final day is about finishing the product, not finding another excuse to rewrite the retrieval engine.

- [ ] polish the search interface and responsive layout.
- [ ] improve result presentation and highlighting.
- [ ] crawl and index a bounded collection of real websites, if time permits.
- [ ] automate browser performance benchmarks.
- [ ] run cpu and memory profiling.
- [ ] repeat concurrent stress tests.
- [ ] complete final security and correctness checks.
- [ ] finalize documentation and benchmark methodology.
- [ ] build release executables.
- [ ] release v1.0.0.

no day 11. we've done enough damage.

see the [release checklist](day-09/next-steps.md).

## how each day works

1. study the relevant concepts.
2. implement the smallest working version.
3. write tests and find out what broke.
4. benchmark it instead of assuming it's fast.
5. optimize the actual bottlenecks.
6. document everything and commit.

occasionally step 5 sends us back to step 3. occasionally it makes things slower.

## scope

### must have

concurrent crawling, 50k+ indexed documents, bm25, persistent storage, a working search interface and reproducible benchmarks.

### additional features

resumable crawling, optimized retrieval algorithms, atomic index reloading, prefix matching, autocomplete and query inspection.

### probably another project for another day

- fuzzy search and spelling correction.
- phrase and proximity search.
- pagerank and link-based ranking.
- incremental indexing.
- near-duplicate detection.
- semantic and hybrid retrieval.
- distributed crawling and index sharding.
- fair performance and relevance comparisons against established search engines.

these are deliberately outside the initial release. the current benchmarks use ag news, and broader relevance evaluation and real-web performance remain separate experiments.

## reading material

most of the project is based on information retrieval fundamentals, systems programming and the occasional trip down a research paper rabbit hole.

- [stanford introduction to information retrieval](https://nlp.stanford.edu/IR-book/)
- [go standard library](https://pkg.go.dev/std)
- [go blog](https://go.dev/blog/)
- [rfc 9309 — robots exclusion protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

more specific readings are available in each day's study notes.

## other documentation

- [architecture](architecture.md)
- [benchmark records](benchmarks.md)
- [refactor report](refactor.md)
- [day 8 remaining performance objectives](day-08/next-steps.md)
- [final release checklist](day-09/next-steps.md)

nine days of building, testing, benchmarking and occasionally questioning why i started this.

one day left.

## Day 10 update — 9 December 2026

The Windows Bleve comparison is recorded in [Day 10 benchmarks](day-10/benchmarks.md). The original 60k latency milestone is met; release cleanup and other competitors remain pending. See [progress](day-10/progress.md), [limitations](day-10/limitations.md) and [next steps](day-10/next-steps.md). Earlier sections are historical records.


The Linux comparison and million-document indexing/HTTP experiments have been completed; final correctness and release checks remain open.


## Final benchmark extension

See [Linux competitive results](day-10/linux-benchmarks.md), [Wikipedia scalability](day-10/scalability.md) and [release limitations](day-10/limitations.md). These are historical measurements; final release validation remains pending.
