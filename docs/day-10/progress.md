# Day 10 — Release verification and external benchmarks

The original ten-day engineering target is met: 60,000 imported AG News documents, concurrent crawler, BM25 retrieval, SGIDX persistence and browser interface. Earlier browser P99 was 5.3 ms against a 20 ms target; not remeasured here.

## Completed

- Production build, full regression, race detection and vet passed. Overall statement coverage 79.5%.
- Corrected PowerShell quoting and used GOB corpus fixtures for native tests; production SGIDX loading remains separate.
- Native sequential median 57.43 µs; native non-exact parallel peak previously reported at 163k QPS.
- Isolated Bleve module, shared tokens, exact match counts, 20 correctness cases passed.
- Repeated sequential comparison: 10.28x geometric mean speedup; parallel: 10.26x.
- Prepared-document index construction, persistent size, warm opening and process memory measured.
- Reference retrieval equivalence and SciFact judged relevance evaluated.
- Replaced invalid latency measurements with QPC measurements and audited scoring explanations.

## Trade-offs and remaining work

SearchGO uses about 52 MiB resident memory versus Bleve's 21 MiB in the warm 60k test. It builds smaller indexes and searches faster, but opens more slowly. Memory optimization is deferred to the next version. Bleve scoring statistics differ and the cause is unresolved. No universal performance or relevance superiority claim.

Windows experiments are complete for the configured Bleve comparison. Root go.mod cleanup, clean commit, release binaries, browser automation/security audit, Linux competitor and larger-corpus experiments were subsequently completed. No v1.0 tag is asserted.

See [benchmarks](benchmarks.md), [study](study.md), [relevance](relevance.md), [limitations](limitations.md), [reproduction](reproduction.md), [next steps](next-steps.md).


## Linux extension and recovery

Linux extension: Bleve, Tantivy, Lucene and three HTTP services were evaluated. Wikipedia indexes from 60k through 1M were built and HTTP-tested. Recovery preserved 80 Linux result files; final source equivalence and regression checks remain pending.

See [Linux results](linux-benchmarks.md) and [scalability](scalability.md).
