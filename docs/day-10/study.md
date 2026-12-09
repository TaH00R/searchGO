# Day 10 — Study notes

## Concepts

Controlled experiments: identical corpus, shared tokens, top-k and count semantics. Distinguish retrieval APIs from end-to-end browser latency. Use geometric mean of ratios for equally weighted workloads, median of repetitions for typical results, and retain raw runs to expose variation.

Concurrency: GOMAXPROCS controls Go scheduling capacity; worker count controls concurrent demand. Throughput is completed work per second, not reciprocal individual latency under parallelism. Race tests check observed races, not formal correctness.

Memory: working set, private committed bytes, live heap and bytes allocated per operation answer different questions. Persistent indexes may load lazily, while decoded postings trade memory for speed.

Relevance: nDCG rewards relevant high ranks; MRR measures first relevant position; recall measures relevant documents recovered. Matching counts do not establish ranking quality. BM25 variants can differ in length norms and frequency transforms.

Measurement: QPC provides high-resolution ticks on Windows; compare clock resolution against query duration. Record percentiles and outliers, and distinguish median-of-rounds from pooled data.

## Recommended reading (not a claim of completed reading)

- [Go testing](https://pkg.go.dev/testing)
- [Go race detector](https://go.dev/doc/articles/race_detector)
- [Bleve v2 mapping](https://pkg.go.dev/github.com/blevesearch/bleve/v2/mapping)
- [Stanford IR book](https://nlp.stanford.edu/IR-book/)
- [BEIR](https://github.com/beir-cellar/beir)
- [Microsoft high-resolution timestamps](https://learn.microsoft.com/en-us/windows/win32/sysinfo/acquiring-high-resolution-time-stamps)


## Linux extension and recovery

Additional study topics: closed-loop versus open-loop load, percentile aggregation, resident memory versus allocation counters, shared tokenization and scoring comparability, and reproducible corpus preparation. These are suggested study topics, not claims of readings completed.

See [Linux results](linux-benchmarks.md) and [scalability](scalability.md).
