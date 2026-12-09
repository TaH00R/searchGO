# Linux competitive benchmarks

Historical AG News 60,000-document experiments on CachyOS, Intel i5-13420H. Go 1.27.4, Bleve 2.6.4, Tantivy 0.25.0, Lucene 10.3.2. Library and HTTP comparisons are separate experiments.

## Library mixed workload

20 AND/OR workloads; top 10, shared analyzed tokens, exact count enabled or disabled. Medians across recorded rounds (SearchGO five, Tantivy and Lucene fifteen).

| Exact | Workers | SearchGO QPS | Tantivy QPS | Lucene QPS | SearchGO P99 ms | Tantivy P99 ms | Lucene P99 ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| true | 1 | 24,065 | 19,312 | 14,331 | 0.176 | 0.257 | 0.273 |
| true | 4 | 86,549 | 63,125 | 38,598 | 0.183 | 0.309 | 0.377 |
| true | 12 | 82,080 | 85,095 | 48,385 | 0.749 | 0.630 | 1.164 |
| true | 24 | 69,108 | 81,147 | 45,294 | 0.971 | 2.833 | 4.530 |
| true | 48 | 71,236 | 80,403 | 47,656 | 1.145 | 7.066 | 10.002 |
| false | 1 | 20,511 | 15,207 | 24,934 | 0.235 | 0.305 | 0.093 |
| false | 4 | 77,968 | 58,222 | 73,691 | 0.236 | 0.304 | 0.126 |
| false | 12 | 91,008 | 79,528 | 86,578 | 0.825 | 0.578 | 0.302 |
| false | 24 | 88,933 | 80,269 | 82,267 | 0.862 | 2.664 | 3.455 |
| false | 48 | 90,465 | 79,673 | 79,729 | 0.873 | 6.732 | 8.233 |

Tantivy leads exact throughput at 12–48 workers in this run. Lucene leads single-worker nonexact throughput. SearchGO is not universally fastest. Linux Bleve comparison and standalone Tantivy sequential results are retained separately in the raw logs.

## HTTP strict profile

Meilisearch 1.15.0, Typesense 29.0, Elasticsearch 9.2.0; localhost, ten AND queries, top 10, three approximately three-second rounds. Competitors run in containers; SearchGO runs natively.

| Clients | SearchGO QPS | Meili QPS | Elasticsearch QPS | Typesense QPS | SearchGO P99 ms | Meili P99 ms | Elasticsearch P99 ms | Typesense P99 ms |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 6,605 | 2,971 | 956 | 671 | 0.588 | 0.673 | 2.422 | 9.547 |
| 4 | 21,035 | 4,028 | 3,739 | 2,573 | 0.786 | 2.077 | 2.247 | 11.678 |
| 12 | 22,841 | 3,986 | 4,339 | 2,375 | 1.626 | 6.296 | 6.267 | 33.303 |
| 24 | 29,803 | 4,728 | 5,494 | 2,486 | 2.730 | 9.499 | 10.535 | 59.600 |
| 48 | 32,452 | 4,381 | 6,283 | 2,499 | 5.049 | 19.368 | 17.834 | 139.978 |

Across strict and native profiles: 2,992,533 requests, 0 reported errors. Strict count agreement: SearchGO, Elasticsearch and Typesense 10/10; Meilisearch 9/10. Native profiles differ in semantics; Elasticsearch native OR validation used AND expectations, so those mismatch flags are not evidence of incorrect OR retrieval. HTTP response sizes, scoring and features differ. Process RSS and container memory are not equivalent.

## Evidence

- [Bleve Linux](../../benchmarks/results/linux/bleve-20261209-185805/)
- [Tantivy sequential](../../benchmarks/results/linux/tantivy-sequential.txt)
- [Phase A](../../benchmarks/results/linux/phase-a-20261209-193913/)
- [Phase B](../../benchmarks/results/linux/phase-b-20261209-205613/)
