# Day 4 — Document processing and NLP

## Implementation
Built internal/document: HTML extraction, metadata/headings, Unicode tokenization, case folding and NFC normalization, optional English stopwords and Porter2-style Snowball stemming, term frequencies, document length and canonical fingerprints. Integrated document processing into crawler workers with shared parsed DOM and metadata-only processing. Navigation links remain discoverable even when content is not indexable.

Optimizations targeted whitespace handling, ASCII normalization, repeated extraction, token allocation and repeated stemming. The corpus storage hash remains distinct from the new canonical fingerprint; do not assume persistent canonical deduplication has been migrated.

## Verification
99.6% statement coverage. Four 30-second fuzz campaigns passed: whitespace 8,976,967 executions; normalization 1,118,381; tokenizer 4,714,010; fingerprint 4,149,156. Repository-wide vet, tests and race tests passed after integration.

| Benchmark | Baseline median | Optimized median |
|---|---:|---:|
| Small/default | 95.65 µs | 40.00 µs |
| Medium/default | 433.86 µs | 240.02 µs |
| Large/full | 8.715 ms | 2.083 ms |
| Existing document/default | 280.84 µs | 63.32 µs |
| Synthetic 50k corpus | 1.621 s | 0.629 s |

Synthetic 50k corpus reached 79,459 docs/s median; cumulative allocation fell from about 1.462 GB to 336.4 MB, and allocations from 1.4 million to about 400,000. This excludes network, index construction and storage. Later tokenizer-only measurements were noisy; Unicode speed improvement was not established.

## Blog angle
Search quality starts before ranking. Explain Unicode correctness, stemming vs lemmatization, and how fuzzing guards optimized code against semantic regressions.

## Evidence note
Reconstructed from project conversations and developer-reported test/benchmark logs. Hardware for reported local benchmarks: Windows amd64, Intel Core i5-13420H.

[Study notes](study.md) · [Roadmap](../roadmap.md)
