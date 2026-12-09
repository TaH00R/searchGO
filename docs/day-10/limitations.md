# Benchmark limitations

- Warm in-process APIs, not interchangeable HTTP services; SearchGO decoded RAM index vs Bleve persistent index. Features and result handling differ.
- Shared tokens and exact counts do not establish identical scoring. Bleve's observed field length statistic requires further investigation.
- AG News is imported, not a 60k-page live crawl. Ten queries in two modes are a narrow workload. SciFact is a single relevance dataset.
- Sequential repetitions are grouped by engine and show variability; balanced power plan and dirty benchmark tree limit reproducibility. Alternating rounds help but do not eliminate thermal or scheduling effects.
- No cold-cache, sustained open-loop load or incremental indexing results. Million-document HTTP measurements are now available separately. QPC instrumentation adds overhead; median round percentiles are not pooled percentiles. Outliers remain.
- Earlier timer results invalid; do not publish latency.txt. Native non-exact throughput and exact-count comparisons are separate.
- Memory figures include process baseline, not total system cache. Allocation counters are not RSS.
- Six competitors have now been measured on selected AG News workloads; no million-document competitor comparison exists. Release checks after cleanup and clean commit are pending.


## Linux extension and recovery

The original Linux tree was not fully preserved. Reconstructed Tantivy and scalability scripts and regenerated dependencies are not proof of exact reproduction. The 1M differential correctness check is missing. Short closed-loop tests do not establish production capacity or feature parity. The original browser target and the Wikipedia HTTP measurements are different endpoints.

See [Linux results](linux-benchmarks.md) and [scalability](scalability.md).
