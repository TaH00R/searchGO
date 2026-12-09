# Wikipedia scalability

Historical Linux run, 9 December 2026. Intel i5-13420H, 15 GiB RAM. Nested prefixes of the imported English Wikipedia snapshot 20231101.en; not a live crawl. Articles truncated to 1,000 whitespace-separated words. Corpus SHA-256 recorded during preparation: `5315c7e05fe67e03d18b72ae1340d2fd37e74257a22f0bb2fcca0d1d60c3d239` (not rehashed during recovery).

## Index construction

| Documents | Vocabulary | Tokens | Postings | Index MiB | Wall s | Peak RSS GiB |
|---:|---:|---:|---:|---:|---:|---:|
| 60,000 | 520,874 | 29,954,117 | 13,952,407 | 37.97 | 6.82 | 0.73 |
| 100,000 | 709,818 | 48,853,125 | 22,818,601 | 61.47 | 11.31 | 1.08 |
| 250,000 | 1,261,359 | 117,525,745 | 55,186,531 | 146.59 | 25.26 | 2.48 |
| 500,000 | 1,877,538 | 223,700,431 | 105,589,221 | 279.05 | 46.82 | 4.33 |
| 1,000,000 | 2,781,109 | 410,436,719 | 195,577,201 | 519.60 | 90.05 | 7.82 |

## HTTP measurements

9,773,550 reported requests, 0 errors, 300 rounds. Each configuration uses three approximately three-second closed-loop rounds, 16 repeated queries, top 10 results, localhost. QPS and P99 are medians of round values, not pooled percentiles. HTTP success is not ranking correctness.

| Corpus | Mode | Exact count requested | Clients | QPS | P99 ms | Worst ms |
|---|---|---|---:|---:|---:|---:|
| 60k | and | true | 1 | 5,800 | 0.653 | 2.261 |
| 60k | and | true | 4 | 28,180 | 0.643 | 2.342 |
| 60k | and | true | 12 | 21,831 | 1.655 | 7.436 |
| 60k | and | true | 24 | 27,854 | 2.703 | 11.703 |
| 60k | and | true | 48 | 30,101 | 4.996 | 14.052 |
| 60k | and | false | 1 | 5,981 | 0.639 | 1.220 |
| 60k | and | false | 4 | 19,023 | 0.857 | 3.389 |
| 60k | and | false | 12 | 22,756 | 1.509 | 9.290 |
| 60k | and | false | 24 | 28,156 | 2.641 | 11.130 |
| 60k | and | false | 48 | 29,779 | 5.062 | 15.655 |
| 60k | or | true | 1 | 5,263 | 0.603 | 1.791 |
| 60k | or | true | 4 | 17,406 | 0.812 | 3.627 |
| 60k | or | true | 12 | 21,090 | 1.536 | 5.091 |
| 60k | or | true | 24 | 25,757 | 2.772 | 11.466 |
| 60k | or | true | 48 | 27,394 | 5.257 | 15.309 |
| 60k | or | false | 1 | 6,554 | 0.406 | 1.183 |
| 60k | or | false | 4 | 20,334 | 0.554 | 3.308 |
| 60k | or | false | 12 | 23,084 | 1.374 | 8.303 |
| 60k | or | false | 24 | 29,237 | 2.470 | 8.847 |
| 60k | or | false | 48 | 31,646 | 4.553 | 16.615 |
| 100k | and | true | 1 | 4,371 | 1.012 | 1.225 |
| 100k | and | true | 4 | 16,312 | 1.296 | 4.919 |
| 100k | and | true | 12 | 18,060 | 2.123 | 11.484 |
| 100k | and | true | 24 | 21,160 | 3.574 | 14.429 |
| 100k | and | true | 48 | 22,660 | 6.549 | 19.114 |
| 100k | and | false | 1 | 4,339 | 1.037 | 1.853 |
| 100k | and | false | 4 | 14,197 | 1.358 | 2.568 |
| 100k | and | false | 12 | 18,299 | 2.088 | 4.412 |
| 100k | and | false | 24 | 21,348 | 3.557 | 10.310 |
| 100k | and | false | 48 | 22,738 | 6.580 | 20.504 |
| 100k | or | true | 1 | 3,845 | 0.950 | 2.106 |
| 100k | or | true | 4 | 12,825 | 1.278 | 2.795 |
| 100k | or | true | 12 | 16,251 | 2.063 | 6.135 |
| 100k | or | true | 24 | 18,998 | 3.771 | 14.394 |
| 100k | or | true | 48 | 19,997 | 7.140 | 24.206 |
| 100k | or | false | 1 | 5,041 | 0.618 | 1.543 |
| 100k | or | false | 4 | 15,781 | 0.835 | 2.483 |
| 100k | or | false | 12 | 18,925 | 1.622 | 6.241 |
| 100k | or | false | 24 | 23,054 | 2.919 | 17.454 |
| 100k | or | false | 48 | 24,528 | 5.757 | 19.197 |
| 250k | and | true | 1 | 2,391 | 2.401 | 5.437 |
| 250k | and | true | 4 | 8,741 | 2.914 | 3.717 |
| 250k | and | true | 12 | 10,160 | 4.747 | 12.099 |
| 250k | and | true | 24 | 10,218 | 8.221 | 24.736 |
| 250k | and | true | 48 | 10,583 | 14.223 | 33.353 |
| 250k | and | false | 1 | 2,383 | 2.395 | 4.733 |
| 250k | and | false | 4 | 7,672 | 3.198 | 7.087 |
| 250k | and | false | 12 | 10,403 | 4.575 | 12.089 |
| 250k | and | false | 24 | 11,419 | 7.302 | 20.409 |
| 250k | and | false | 48 | 11,802 | 13.182 | 30.112 |
| 250k | or | true | 1 | 2,063 | 2.245 | 3.953 |
| 250k | or | true | 4 | 6,589 | 3.012 | 10.850 |
| 250k | or | true | 12 | 8,892 | 4.371 | 7.903 |
| 250k | or | true | 24 | 9,759 | 7.660 | 20.167 |
| 250k | or | true | 48 | 10,032 | 15.246 | 42.685 |
| 250k | or | false | 1 | 2,832 | 1.376 | 2.629 |
| 250k | or | false | 4 | 8,841 | 1.850 | 3.835 |
| 250k | or | false | 12 | 11,482 | 2.887 | 7.022 |
| 250k | or | false | 24 | 12,874 | 5.320 | 19.326 |
| 250k | or | false | 48 | 13,720 | 9.786 | 22.597 |
| 500k | and | true | 1 | 1,512 | 3.952 | 4.885 |
| 500k | and | true | 4 | 4,789 | 5.061 | 6.941 |
| 500k | and | true | 12 | 5,945 | 9.298 | 18.483 |
| 500k | and | true | 24 | 6,393 | 14.188 | 30.797 |
| 500k | and | true | 48 | 6,458 | 29.528 | 58.550 |
| 500k | and | false | 1 | 1,446 | 3.898 | 5.360 |
| 500k | and | false | 4 | 4,344 | 5.990 | 8.300 |
| 500k | and | false | 12 | 6,114 | 9.163 | 21.129 |
| 500k | and | false | 24 | 6,446 | 14.320 | 34.767 |
| 500k | and | false | 48 | 6,433 | 29.433 | 63.231 |
| 500k | or | true | 1 | 1,302 | 3.871 | 5.188 |
| 500k | or | true | 4 | 3,745 | 5.803 | 6.316 |
| 500k | or | true | 12 | 5,119 | 8.621 | 14.418 |
| 500k | or | true | 24 | 5,442 | 15.006 | 38.445 |
| 500k | or | true | 48 | 5,493 | 36.106 | 66.480 |
| 500k | or | false | 1 | 1,670 | 2.565 | 3.915 |
| 500k | or | false | 4 | 5,159 | 3.446 | 3.846 |
| 500k | or | false | 12 | 7,006 | 5.156 | 11.132 |
| 500k | or | false | 24 | 7,703 | 9.124 | 21.611 |
| 500k | or | false | 48 | 7,813 | 20.168 | 40.204 |
| 1m | and | true | 1 | 817 | 5.818 | 10.188 |
| 1m | and | true | 4 | 3,317 | 7.912 | 11.295 |
| 1m | and | true | 12 | 3,276 | 19.238 | 38.189 |
| 1m | and | true | 24 | 3,390 | 29.501 | 55.779 |
| 1m | and | true | 48 | 3,416 | 60.028 | 120.237 |
| 1m | and | false | 1 | 872 | 6.422 | 11.085 |
| 1m | and | false | 4 | 2,389 | 9.422 | 13.256 |
| 1m | and | false | 12 | 3,345 | 18.202 | 38.398 |
| 1m | and | false | 24 | 3,397 | 28.911 | 54.944 |
| 1m | and | false | 48 | 3,335 | 62.412 | 105.918 |
| 1m | or | true | 1 | 686 | 5.394 | 9.834 |
| 1m | or | true | 4 | 1,800 | 9.272 | 37.273 |
| 1m | or | true | 12 | 2,759 | 17.297 | 32.768 |
| 1m | or | true | 24 | 2,831 | 31.288 | 60.684 |
| 1m | or | true | 48 | 2,891 | 75.798 | 174.165 |
| 1m | or | false | 1 | 1,033 | 4.692 | 5.599 |
| 1m | or | false | 4 | 2,865 | 6.280 | 6.566 |
| 1m | or | false | 12 | 3,967 | 9.711 | 15.582 |
| 1m | or | false | 24 | 4,204 | 18.911 | 36.611 |
| 1m | or | false | 48 | 4,205 | 47.210 | 122.160 |

## Interpretation

All four modes meet median round P99 < 20 ms at 250k/48 clients, 500k/24 clients and 1M/12 clients. At 1M/24 only OR nonexact meets the target; at 48 none do. The million-document server resident memory was about 2.90 GiB with zero process swap at the recorded checkpoint. The initial load failed the SGIDX file-size guard; increasing file, term and posting limits enabled startup. This is a configuration change, not a retrieval optimization. The larger limits increase potential memory exposure.

The full million-document differential correctness test is missing. Smaller-corpus memory checkpoints and final shutdown resource statistics are incomplete. No competing engine was tested on this Wikipedia workload. Do not infer browser latency from HTTP latency.

Raw evidence: [scalability logs](../../benchmarks/results/linux/scalability/).
