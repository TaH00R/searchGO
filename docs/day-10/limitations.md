# Benchmark limitations

- Warm in-process APIs, not interchangeable HTTP services; SearchGO decoded RAM index vs Bleve persistent index. Features and result handling differ.
- Shared tokens and exact counts do not establish identical scoring. Bleve's observed field length statistic requires further investigation.
- AG News is imported, not a 60k-page live crawl. Ten queries in two modes are a narrow workload. SciFact is a single relevance dataset.
- Sequential repetitions are grouped by engine and show variability; balanced power plan and dirty benchmark tree limit reproducibility. Alternating rounds help but do not eliminate thermal or scheduling effects.
- No cold-cache, sustained open-loop load, incremental indexing or million-document results. QPC instrumentation adds overhead; median round percentiles are not pooled percentiles. Outliers remain.
- Earlier timer results invalid; do not publish latency.txt. Native non-exact throughput and exact-count comparisons are separate.
- Memory figures include process baseline, not total system cache. Allocation counters are not RSS.
- Remaining competitors not measured. Release checks after cleanup and clean commit are pending.
