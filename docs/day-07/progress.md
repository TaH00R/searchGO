# Day 7 — Custom Binary Index Storage Engine

**Project:** SearchGO  
**Date:** December 7, 2026  
**Status:** Completed  
**Language:** Go  
**Platform:** Windows AMD64  
**Hardware:** Intel Core i5-13420H, 12 logical processors

## 1. Objective

Replace Go's general-purpose GOB serialization with a compact, high-performance, deterministic binary index format designed specifically for SearchGO.

The primary objective was to load a complete inverted index containing 60,000 documents in under 20 milliseconds while preserving retrieval correctness and backward compatibility.

## 2. Deliverables

- [x] Custom binary index format — SGIDX v1
- [x] Variable-length integer encoding
- [x] Delta-compressed postings
- [x] Front-coded term dictionary
- [x] Binary document serialization
- [x] Configuration serialization
- [x] CRC32C integrity verification
- [x] Defensive binary parsing and resource limits
- [x] Contiguous postings arena
- [x] Document and dictionary string arenas
- [x] Parallel postings reconstruction
- [x] Adaptive worker selection
- [x] Compact workload partitioning
- [x] Specialized integer decoding
- [x] Fused postings decoding
- [x] Exact-capacity serialization
- [x] Safe filesystem publication
- [x] Automatic format detection
- [x] Legacy GOB compatibility
- [x] Indexer CLI integration
- [x] Search CLI integration
- [x] Ranking equivalence tests
- [x] CPU and memory profiling
- [x] Filesystem benchmarks
- [x] Warm-search benchmarks

## 3. Dataset

The AG News corpus was used for performance evaluation and correctness verification.

| Metric | Value |
|---|---:|
| Documents | 60,000 |
| Unique terms | 48,514 |
| Total tokens | 2,395,625 |
| Total postings | 1,973,542 |
| Average document length | 39.93 |
| Duplicate documents | 0 |
| Empty documents | 0 |

## 4. Development Phases

### 4.1 GOB Baseline

Established a performance baseline for the existing serialization implementation.

Optimized GOB loading by adopting decoded snapshot structures directly instead of unnecessarily reconstructing the index.

GOB remained the reference implementation throughout development.

### 4.2 Variable-Length Integer Encoding

Implemented a uint32 varint codec for compact integer representation.

Small integers require fewer bytes, reducing the storage requirements for document IDs, term frequencies and metadata.

Added malformed-input validation, overflow detection and differential fuzz testing.

### 4.3 Delta-Compressed Postings

Replaced absolute document IDs with differences between consecutive document IDs.

Each posting is represented by:

- Document ID gap.
- Term frequency.

Both values are encoded using unsigned varints.

Results:

| Metric | Value |
|---|---:|
| Uncompressed postings | 15.06 MiB |
| Compressed postings | 4.376 MiB |
| Compression ratio | 3.441× |
| Storage reduction | 70.94% |
| Average bytes per posting | 2.325 |

### 4.4 SGIDX Binary Format

Designed a versioned binary file format with a fixed-size header and independently identifiable sections.

The format contains:

1. Header.
2. Analyzer configuration.
3. Document metadata.
4. Term dictionary.
5. Compressed postings.
6. CRC32C checksum.

The implementation uses explicit little-endian encoding for fixed-width header fields.

### 4.5 Front-Coded Dictionary

Sorted the vocabulary lexicographically and compressed consecutive terms using shared prefixes.

Instead of storing every term in full, dictionary entries contain a prefix length and the remaining suffix.

The resulting dictionary occupies approximately 0.310 MiB.

Measured prefix payload reduction: 64.21%.

### 4.6 Contiguous Memory Arenas

Replaced individual postings-list allocations with one contiguous backing array.

Document strings and dictionary terms were reconstructed using shared string backing storage.

This significantly reduced allocation counts and garbage collection pressure.

| Component | Initial allocations | Optimized allocations |
|---|---:|---:|
| Document decoding | 60,001 | 2 |
| Dictionary decoding | 78,448 | 3 |

Full slice expressions restrict postings-list capacities to prevent append operations from overwriting adjacent arena regions.

### 4.7 Parallel Postings Reconstruction

Implemented bounded parallel reconstruction of independent postings lists.

Workers receive disjoint output regions in the shared postings arena.

The final term map is constructed sequentially to avoid concurrent map writes.

Worker selection considers:

- Available Go runtime processors.
- Posting count.
- Vocabulary size.
- Maximum automatic worker count.

The initial automatic worker limit is eight.

Parallel reconstruction reduced the measured postings reconstruction latency to approximately 7–8 milliseconds in favorable benchmark configurations.

### 4.8 Specialized Decoding

CPU profiling identified integer decoding and postings reconstruction as dominant CPU consumers.

Implemented:

- Specialized uint32 varint decoding.
- Loop unrolling.
- Single-byte integer fast paths.
- Fused document-gap and frequency decoding.
- Combined continuation-bit checks.

Measured corpus distribution:

| Property | Percentage |
|---|---:|
| Single-byte document gaps | 69.16% |
| Two-byte document gaps | 29.19% |
| Three-byte document gaps | 1.66% |
| Single-byte frequencies | 100% |

The fused fast path applies to approximately 69.16% of postings.

### 4.9 Compact Parallel Planning

Eliminated the temporary per-term task array.

The new planner derives decoding positions directly from dictionary entries and stores only worker range boundaries.

| Metric | Original | Compact |
|---|---:|---:|
| Planning latency | 1.055 ms | 0.512 ms |
| Allocated bytes | 1,556,608 | 256 |
| Auxiliary space | O(T) | O(W) |

T represents the number of terms, while W represents the number of workers.

### 4.10 Exact-Capacity Serialization

Calculated document and dictionary section sizes before serialization.

Allocated the final output buffer once and encoded sections directly into their final positions.

This eliminated intermediate buffer growth and copying.

Writer allocations decreased from 67 to 4 per operation.

### 4.11 Safe Filesystem Persistence

Implemented temporary-file publication.

The persistence layer writes, synchronizes and closes a temporary file before attempting to replace the destination.

Failed serialization and simulated write failures preserve the existing index.

Universal atomic replacement and power-loss durability are not guaranteed by this implementation.

### 4.12 CLI Integration

Integrated SGIDX into the production indexer and search commands.

New indexes use SGIDX by default.

Legacy GOB indexes remain supported.

The search command detects the storage format from file contents rather than relying exclusively on filename extensions.

## 5. Final Performance

| Metric | GOB | SGIDX |
|---|---:|---:|
| Serialized size | 16.273 MiB | 7.256 MiB |
| In-memory reader loading | 82.119 ms | 11.137 ms |
| Warm-cache filesystem loading | 140.611 ms | 16.564 ms |
| In-memory serialization | 81.094 ms | 39.428 ms |
| Serialization allocations | 97,092 | 4 |
| Reader loading allocations | 254,421 | 160 |

Direct SGIDX unmarshalling achieved a median latency of 9.893 milliseconds.

Filesystem loading achieved an 8.49× improvement over GOB in the measured benchmark session.

## 6. Correctness and Reliability

| Verification | Result |
|---|---|
| Unit tests | Passed |
| Repository regression tests | Passed |
| Race detection | Passed |
| Static analysis | Passed |
| Differential fuzz testing | Passed |
| Binary format round-trip tests | Passed |
| Corruption detection | Passed |
| Truncation detection | Passed |
| Resource-limit enforcement | Passed |
| Failed-write preservation | Passed |
| Filesystem equivalence | Passed |
| Index package statement coverage | 96.8% |

Ranking verification:

- 19 distinct queries.
- 1,368 tested configurations.
- 855 successful ranking comparisons.
- 513 configurations rejected identically by both implementations.
- Zero observed ranking or score mismatches.

Successful comparisons preserved document ordering, bit-exact BM25 scores, match-count metadata and retrieval strategies.

## 7. Newly Identified Bottleneck

After storage optimization, adaptive ranker initialization became the primary startup bottleneck.

| Component | Median latency |
|---|---:|
| Document processor | 4.225 µs |
| BM25 ranker | 186.083 µs |
| Adaptive ranker | 22.078 ms |
| Complete initialization | 27.726 ms |

CPU profiling attributes 86.92% of sampled cumulative initialization CPU time to NewBlockMaxRanker.

Adaptive ranker construction currently performs approximately 48,791 allocations.

This is the next major optimization opportunity.

## 8. Acceptance Criteria

| Objective | Target | Actual | Status |
|---|---:|---:|---|
| Document count | 50,000+ | 60,000 | Pass |
| Index size | Under 10 MiB | 7.256 MiB | Pass |
| Reader loading | Under 20 ms | 11.137 ms | Pass |
| Direct unmarshalling | Under 10 ms | 9.893 ms | Pass |
| Filesystem loading | Under 20 ms | 16.564 ms | Pass |
| Writer allocations | Under 10 | 4 | Pass |
| Reader allocations | Under 200 | 160 | Pass |
| Writer allocated memory | Under 12 MiB | 9.85 MiB | Pass |
| Reader allocated memory | Under 25 MiB | 32.58 MiB | Missed |
| Writer latency | Under 35 ms | 39.428 ms | Missed |

The primary storage-loading objective has been achieved.

## 9. Known Limitations

- Filesystem benchmarks generally benefit from the operating system's page cache.
- Cold-storage loading latency has not been established.
- Complete CLI execution remains above 20 milliseconds.
- Adaptive ranker initialization performs unnecessary eager preprocessing for some queries.
- SGIDX currently reconstructs the complete index into memory.
- Incremental index updates and segment merging are not implemented.
- Legacy GOB files should be treated as trusted inputs.
- CRC32C detects accidental corruption but does not provide cryptographic authentication.
- Cross-platform crash-durable file replacement requires further work.
- Comparative benchmarks against external search engines remain pending.

## 10. Day 8 Roadmap

1. Optimize Block-Max metadata construction.
2. Introduce contiguous ranking metadata storage.
3. Investigate lazy and
