# Day 7 — Study Notes

## Custom Binary Storage, Compression and Performance Engineering

**Project:** SearchGO  
**Implementation language:** Go  
**Topics:** Information retrieval, serialization, compression, memory management, concurrency and profiling.

## 1. Learning Objectives

Understand how specialized storage formats can outperform general-purpose serialization by exploiting knowledge about the underlying data structures.

Study how CPU execution, memory allocation, data locality, compression and parallelism interact in a real search engine.

Develop a repeatable methodology for measuring and improving performance without sacrificing correctness.

## 2. General-Purpose vs Specialized Serialization

General-purpose serialization formats must support a broad range of data types and structures.

Go's GOB package supports encoding Go values and reconstructing their types, making it convenient for application development.

SearchGO has a relatively predictable storage structure:

- Document metadata.
- Analyzer configuration.
- Sorted vocabulary.
- Ordered postings lists.
- Integer frequencies.

A specialized format can exploit these constraints.

Instead of storing generic structural information repeatedly, SGIDX uses an explicitly defined binary layout.

### Key Learning

General-purpose abstractions improve convenience. Specialized representations can improve efficiency when the structure and semantics of the data are known.

### Recommended Reading

- Go encoding/gob package: https://pkg.go.dev/encoding/gob
- Go encoding/binary package: https://pkg.go.dev/encoding/binary
- Protocol Buffers encoding guide: https://protobuf.dev/programming-guides/encoding/

## 3. Binary Representation and Endianness

Endianness describes the byte order used to represent multi-byte values.

Little-endian representation stores the least significant byte first.

For example, the integer `0x12345678` is represented as:

`78 56 34 12`

Big-endian representation stores the most significant byte first:

`12 34 56 78`

SGIDX uses little-endian encoding for fixed-width header fields.

### Why Explicit Encoding Matters

Writing an in-memory Go structure directly to disk would create dependencies on its memory layout, padding and architecture.

Explicit binary encoding provides control over the file representation.

A binary specification must define:

- Integer widths.
- Byte order.
- Section boundaries.
- Format versions.
- Validation rules.

### Recommended Reading

- Go binary package: https://pkg.go.dev/encoding/binary
- Go language specification: https://go.dev/ref/spec

## 4. Variable-Length Integer Encoding

Fixed-width uint32 values always occupy four bytes.

Varints instead represent small integers using fewer bytes.

Each byte contributes seven data bits. The remaining bit indicates whether another byte follows.

Examples:

| Integer | Encoded bytes |
|---:|---|
| 1 | `01` |
| 127 | `7F` |
| 128 | `80 01` |
| 300 | `AC 02` |
| 4,294,967,295 | `FF FF FF FF 0F` |

The number of bytes grows approximately logarithmically with the integer's magnitude.

### Implementation Considerations

The decoder must detect:

- Missing bytes.
- Unterminated values.
- Overflow.
- Excessively long encodings.

A uint32-specific decoder can exploit its five-byte maximum representation.

### What SearchGO Measured

The specialized decoder reduced median primitive decoding latency from 5.264 ns to 2.851 ns.

### Recommended Reading

- Protocol Buffers base-128 varints: https://protobuf.dev/programming-guides/encoding/#varints
- Go Uvarint implementation: https://go.dev/src/encoding/binary/varint.go

## 5. Delta Encoding

Inverted indexes contain sorted document IDs.

Instead of storing every absolute ID, delta encoding stores the difference between consecutive IDs.

Example:

Original IDs:

`1000, 1005, 1007, 1010`

Delta representation:

`1000, 5, 2, 3`

The differences are often much smaller than the original values.

Combining delta encoding with varints reduces the storage required for postings lists.

### Complexity

Encoding requires one pass through the list.

Decoding requires one pass to reconstruct cumulative document IDs.

Both operations have O(n) time complexity.

### SearchGO Results

The postings representation was reduced from 15.06 MiB to 4.376 MiB.

Compression ratio: 3.441×.

### Recommended Reading

- Introduction to Information Retrieval, Chapter 5 — Index Compression: https://nlp.stanford.edu/IR-book/
- Stanford IR Book, postings file compression: https://nlp.stanford.edu/IR-book/html/htmledition/postings-file-compression-1.html

## 6. Front Coding

Sorted dictionaries often contain adjacent terms with common prefixes.

Examples:

- compute
- computer
- computing

Front coding stores the shared prefix length and the remaining suffix.

This avoids repeatedly storing identical character sequences.

### Trade-offs

Advantages:

- Reduced dictionary storage.
- Relatively simple encoding.
- Effective compression of sorted vocabulary.

Disadvantages:

- Sequential dependencies during reconstruction.
- Arbitrary entry decoding may require preceding entries.
- Additional validation is needed for malformed prefix lengths.

SearchGO reconstructs the dictionary before parallel postings decoding.

### SearchGO Results

- Vocabulary: 48,514 terms.
- Dictionary size: 325,288 bytes.
- Average: 6.705 bytes per term.
- Prefix payload reduction: 64.21%.

### Recommended Reading

- Stanford IR Book, dictionary compression: https://nlp.stanford.edu/IR-book/html/htmledition/dictionary-compression-1.html
- Introduction to Information Retrieval, Chapter 5: https://nlp.stanford.edu/IR-book/

## 7. Memory Allocation and Garbage Collection

Allocating one object for every document, term or postings list creates substantial allocation pressure.

Even when individual allocations are small, their aggregate cost includes:

- Allocator bookkeeping.
- Garbage collector work.
- Object scanning.
- Memory initialization.
- Potential fragmentation.
- Poor data locality.

SearchGO reduced these costs by sharing backing storage.

### Postings Arena

Allocate one large postings array.

Represent individual term lists as slices into that array.

Benefits:

- Fewer allocations.
- Contiguous storage.
- No separate backing array for every term.
- Potentially better locality.

### String Arena

Use strings.Builder to construct shared immutable string backing storage.

Reconstructed strings reference appropriate portions of the builder's accumulated contents.

The builder may allocate additional backing arrays when it grows. Therefore, correct capacity planning remains useful.

This is an application-level arena pattern, not a dependency on an experimental Go arena allocator.

### SearchGO Results

Document decoding allocations:

60,001 → 2.

Dictionary decoding allocations:

78,448 → 3.

### Important Lesson

Reducing allocations does not automatically improve execution time.

The string arena initially produced inconsistent latency improvements despite a dramatic reduction in allocations.

Measurements must distinguish between allocation count, allocated bytes, retained memory and wall-clock latency.

### Recommended Reading

- A Guide to the Go Garbage Collector: https://go.dev/doc/gc-guide
- Go slices: usage and internals: https://go.dev/blog/slices-intro
- Go strings.Builder: https://pkg.go.dev/strings#Builder
- Effective Go: https://go.dev/doc/effective_go

## 8. Full Slice Expressions

Go supports three-index slice expressions:

`slice[low:high:max]`

Length equals `high - low`.

Capacity equals `max - low`.

When sharing a large backing array, unrestricted capacity can allow append operations to overwrite data belonging to another logical region.

Restricting capacity prevents an append from extending into neighboring postings lists.

This was particularly important in SearchGO's parallel reconstruction implementation.

### Recommended Reading

- Go specification, full slice expressions: https://go.dev/ref/spec#Full_slice_expressions

## 9. CPU Cache Locality

Processors access data from multiple memory hierarchy levels.

Contiguous data structures can improve locality because adjacent values are more likely to occupy nearby memory addresses.

Potential benefits include:

- Fewer cache misses.
- More effective prefetching.
- Reduced pointer chasing.
- Improved traversal efficiency.

SearchGO's postings arena stores posting records in a contiguous backing array rather than many separately allocated arrays.

Cache-locality benefits are plausible, but this project has not yet isolated their effect using hardware performance counters.

### Recommended Reading

- What Every Programmer Should Know About Memory — Ulrich Drepper: https://people.freebsd.org/~lstewart/articles/cpumemory.pdf

## 10. Parallel Reconstruction

Each term's postings list can be decoded independently after its boundaries are known.

SearchGO exploits this independence using bounded parallelism.

Workers read immutable compressed data and write into disjoint regions of a shared postings array.

The term map is constructed after workers finish.

### Why Not One Goroutine per Term?

The AG News index contains 48,514 terms.

Creating one goroutine per term would introduce unnecessary scheduling, stack and synchronization costs.

A bounded number of workers provides controlled concurrency.

### Synchronization

A sync.WaitGroup ensures that all worker operations finish before the reconstructed index is published.

Each worker writes its error into an independent slot.

No concurrent writes to the final term map are required.

### Recommended Reading

- Go sync package: https://pkg.go.dev/sync
- Go runtime package: https://pkg.go.dev/runtime
- The Go memory model: https://go.dev/ref/mem
- Go pipelines and cancellation: https://go.dev/blog/pipelines

## 11. Load Balancing

Equal numbers of terms do not imply equal decoding workloads.

Frequently occurring terms have longer postings lists than rare terms.

SearchGO partitions workloads according to posting counts instead of simply dividing the vocabulary equally.

### Measured Distribution

| Workers | Maximum imbalance |
|---:|---:|
| 2 | 0.03% |
| 4 | 0.38% |
| 6 | 1.00% |
| 8 | 1.32% |
| 12 | 26.58% |

The initial partitioner maintains whole postings lists.

Consequently, exact workload balance is not always possible when a single term has a particularly large postings list.

### Adaptive Concurrency

Parallelism introduces overhead.

Small indexes may be faster to decode sequentially.

SearchGO chooses a worker count according to posting count, term count and available Go execution processors.

The current automatic worker cap is eight.

### Key Learning

The maximum available worker count is not necessarily the fastest configuration.

## 12. Amdahl's Law

Parallel speedup is limited by the portion of a workload that remains sequential.

The theoretical speedup is:

`S(N) = 1 / ((1 - P) + P/N)`

Where:

- P is the parallelizable fraction.
- N is the number of processors.
- S is the theoretical speedup.

For example, if 80% of a workload is parallelizable, increasing the worker count indefinitely cannot produce a speedup greater than 5× under the model's assumptions.

In SearchGO, dictionary reconstruction, parts of validation and final map construction remain sequential.

### Recommended Reading

- Gene M. Amdahl, Validity of the Single Processor Approach to Achieving Large Scale Computing Capabilities, 1967: https://doi.org/10.1145/1465482.1465560

## 13. Compact Workload Planning

The original parallel implementation allocated one task structure per dictionary entry.

This duplicated metadata that already existed in the dictionary.

The optimized implementation stores only worker range boundaries.

Auxiliary space complexity changed from O(T) to O(W).

Where T is vocabulary size and W is worker count.

### SearchGO Results

- Original planning memory: 1,556,608 bytes.
- Compact planning memory: 256 bytes.
- Planning speedup: approximately 2.06×.

### Key Learning

Before introducing a new data structure, determine whether equivalent information already exists elsewhere.

Removing redundant metadata can improve both space complexity and execution time.

## 14. Fast Paths and Loop Unrolling

CPU profiling identified varint decoding as an expensive operation.

The optimized decoder handles common short integers explicitly rather than relying entirely on a general-purpose decoding loop.

This technique is known as loop unrolling.

### Fused Postings Decoding

A posting contains two varints: a document gap and a frequency.

When both occupy one byte, the decoder can read both directly.

The expression:

`(src[0] | src[1]) < 0x80`

checks whether either byte has its continuation bit set.

The general decoder remains available for larger values.

### Data-Driven Optimization

The actual corpus distribution confirmed that:

- 69.16% of gaps occupy one byte.
- 100% of frequencies occupy one byte.
- 69.16% of complete postings qualify for the fused fast path.

### Key Learning

Optimize the common case only after measuring how common it actually is.

Rare cases must still remain correct.

## 15. Preallocation and Exact Sizing

Growing a dynamic buffer can require:

1. Allocating a larger backing array.
2. Copying existing contents.
3. Releasing the old backing array.

When the final encoded size can be calculated cheaply, preallocation avoids much of this overhead.

SearchGO calculates document, dictionary and postings section sizes before allocating the final output buffer.

The complete index is then encoded directly into the buffer.

### Results

Writer allocations:

67 → 4.

Writer allocated memory:

24.04 MiB → 9.85 MiB.

The latency improvement was comparatively small.

### Key Learning

Preallocation trades additional size-computation work for reduced allocation and copying. Its value must be evaluated experimentally.

## 16. CRC32C Integrity Verification

CRC32C is an error-detection algorithm based on polynomial arithmetic.

It produces a compact checksum that changes when input data changes.

SearchGO stores a four-byte CRC32C checksum at the end of the index file.

During loading, the checksum is recomputed and compared with the stored value.

### Important Distinction

CRC32C detects accidental corruption.

It is not designed to resist intentional malicious modification and does not authenticate the origin of an index.

### Hardware Acceleration

Modern processors may provide instructions that accelerate CRC32C computation.

SearchGO's CPU profile identified the hardware-accelerated Castagnoli implementation.

The measured cumulative checksum CPU cost was only approximately 1.5% in the storage profile.

### Recommended Reading

- Go hash/crc32 package: https://pkg.go.dev/hash/crc32

## 17. Defensive Binary Parsing

Binary decoders must not trust input metadata.

Malformed files can contain incorrect lengths, offsets, counts and integer representations.

Validation should occur before:

- Allocating large buffers.
- Constructing slices.
- Performing integer conversions.
- Starting concurrent reconstruction.
- Publishing reconstructed data.

SearchGO checks header structure, resource limits, section boundaries, checksums, dictionary references and document IDs.

### Key Learning

A fast decoder that accepts corrupted data or allocates unbounded memory is not a reliable storage engine.

## 18. Safe Filesystem Persistence

Directly opening an existing file for truncation can destroy a valid index before serialization succeeds.

SearchGO instead uses temporary-file publication.

The sequence is:

1. Create a temporary file in the destination directory.
2. Serialize the new index.
3. Write the complete representation.
4. Synchronize the file.
5. Close it.
6. Attempt replacement using rename.

This protects the existing destination during ordinary serialization and write failures.

### Atomicity vs Durability

Atomicity describes whether observers see an indivisible replacement.

Durability describes whether completed operations survive crashes and power loss.

File synchronization and rename do not automatically establish universal guarantees across all operating systems and filesystems.

### Recommended Reading

- Go os package: https://pkg.go.dev/os
- Go File.Sync: https://pkg.go.dev/os#File.Sync
- Go Rename: https://pkg.go.dev/os#Rename

## 19. Performance Benchmarking

Go benchmarks measure repeated operation execution.

Useful metrics include:

- ns/op: Average execution duration.
- B/op: Allocated bytes per operation.
- allocs/op: Allocation count per operation.
- MB/s: Byte-processing throughput when configured.
- Custom metrics: Documents/sec and postings/sec.

### Benchmark Methodology

Use repeated measurements rather than relying on one run.

Compare equivalent workloads.

Separate setup from timed execution.

Record the hardware, operating system, dataset and configuration.

Distinguish between in-memory operations, filesystem operations, process startup and HTTP request handling.

### SearchGO Lessons

Primitive optimizations did not always translate directly into complete loading improvements.

Some worker configurations exhibited substantial run-to-run variability.

Warm-cache filesystem loading must not be presented as cold-storage performance.

### Recommended Reading

- Go testing package: https://pkg.go.dev/testing
- Go benchmark analysis tools: https://pkg.go.dev/golang.org/x/perf/cmd/benchstat

## 20. CPU and Memory Profiling

Profiling identifies where an application spends computational resources.

CPU profiles help locate expensive functions.

Allocation profiles help locate excessive allocation volume or object creation.

### CPU Profile Columns

- Flat: Time attributed directly to a function.
- Cumulative: Time attributed to a function and its called functions.

### Allocation Profile Types

- alloc_space: Total allocated bytes.
- alloc_objects: Total allocated objects.
- inuse_space: Memory attributed to live allocations.
- inuse_objects: Number of live allocated objects.

### SearchGO Findings

The storage profile identified postings decoding and general-purpose varint decoding as dominant CPU costs.

The initialization profile later identified NewBlockMaxRanker as the primary bottleneck.

Its cumulative sampled CPU contribution was 86.92%.

### Recommended Reading

- Profiling Go Programs: https://go.dev/blog/pprof
- Go diagnostics documentation: https://go.dev/doc/diagnostics
- Go runtime/pprof: https://pkg.go.dev/runtime/pprof

## 21. Fuzz Testing

Fuzz testing generates and mutates inputs to discover unexpected behavior.

SearchGO uses fuzzing to exercise:

- Varint decoding.
- Postings decoding.
- Header decoding.
- Dictionary reconstruction.
- String storage.
- Complete binary payload decoding.
- Parallel decoder equivalence.

Malformed inputs can reveal panics, integer overflow, incorrect bounds checks and inconsistent behavior.

### Differential Testing

Run two implementations on identical input and compare their behavior.

SearchGO compared:

- Specialized varint decoding against the previous decoder.
- Sequential against parallel postings reconstruction.
- Original against compact parallel reconstruction.
- GOB against SGIDX ranking outputs.

A matching result establishes equivalence for the tested input, not mathematical proof of correctness for every possible input.

### Recommended Reading

- Go fuzzing documentation: https://go.dev/doc/fuzz/
- Go fuzzing tutorial: https://go.dev/doc/tutorial/fuzz

## 22. Race Detection

Concurrent writes to shared memory require careful synchronization.

SearchGO uses disjoint arena regions and constructs maps after worker completion.

The race detector checks executed code paths for conflicting unsynchronized memory accesses.

Command:

`go test -race ./internal/index/... ./internal/persistence ./internal/retrieval`

Passing the race detector provides useful evidence but does not prove that untested concurrent workloads are race-free.

### Recommended Reading

- Go race detector: https://go.dev/doc/articles/race_detector
- The Go memory model: https://go.dev/ref/mem

## 23. Storage and Ranking Independence

A storage representation should preserve the semantics of the reconstructed index.

SearchGO's ranking algorithms should not depend on whether the index was stored as GOB or SGIDX.

The ranking-equivalence test verified:

- Document IDs.
- Result ordering.
- Bit-exact floating-point scores.
- Match counts.
- Exact-count metadata.
- Selected retrieval strategies.
- Documents scored.

Results:

855 successful comparisons and zero observed mismatches.

An additional 513 configurations were rejected identically by both implementations.

### Key Learning

Performance improvements are only useful if they preserve the required behavior.

## 24. Persistent Search Services

The final CLI measurements revealed that ranking initialization now costs more than loading the index.

A persistent service avoids paying these costs for every query.

A typical lifecycle is:

1. Load the index once.
2. Initialize the ranking structures.
3. Accept multiple queries.
4. Analyze and rank each query independently.
5. Release resources during shutdown.

This separates startup latency from per-query latency.

SearchGO's measured warm-query medians range from 265 nanoseconds for a nonexistent term to approximately 140 microseconds for the tested four-term query.

HTTP and browser overhead remain unmeasured.

## 25. Suggested Study Order

### Part 1 — Storage Fundamentals

- Binary serialization.
- Endianness.
- Fixed-width and variable-width integers.
- Format versioning.

### Part 2 — Information Retrieval Compression

- Inverted index structure.
- Delta encoding.
- Variable-byte compression.
- Dictionary front coding.

### Part 3 — Memory Engineering

- Slice length and capacity.
- Shared backing arrays.
- String construction.
- Garbage collection.
- Preallocation.

### Part 4 — Performance Engineering

- Parallel decoding.
- Workload partitioning.
- Amdahl's law.
- Fast paths.
- CPU profiling.
- Allocation profiling.

### Part 5 — Reliability

- Input validation.
- Checksums.
- Fuzz testing.
- Race detection.
- Differential testing.
- Filesystem publication.

## 26. Further Research

Topics worth studying after SGIDX v1:

- Elias gamma and delta coding.
- Golomb and Rice coding.
- Simple-9 and Simple-16.
- Group Varint.
- Stream VByte.
- SIMD integer decoding.
- PForDelta and block packing.
- Memory-mapped index structures.
- Segment-based index storage.
- Log-structured storage.
- Incremental indexing.
- Persisted ranking metadata.
- Block-Max WAND construction.

Recommended papers:

- Stream VByte: Faster Byte-Oriented Integer Compression — https://arxiv.org/abs/1709.08990
- Decoding Billions of Integers per Second Through Vectorization — https://arxiv.org/abs/1209.2137
- Faster Top-k Document Retrieval Using Block-Max Indexes — https://doi.org/10.1145/2009916.2010048

These are further-study references, not algorithms already implemented in SGIDX v1.

## 27. Blog Article Outline

### Suggested Title

Building a Custom Search Engine in Go — How I Replaced GOB with a 10 ms Binary Index Format

### Introduction

Explain why a working inverted index was not sufficient and why serialization became a performance bottleneck.

### Part 1 — Establishing the Baseline

Describe the original GOB implementation and its loading and allocation costs.

### Part 2 — Designing SGIDX

Explain the binary layout and why a search-specific representation was appropriate.

### Part 3 — Compressing the Index

Demonstrate delta encoding, varints and front-coded dictionaries using small examples.

### Part 4 — Eliminating Allocations

Explain shared postings arenas, string backing storage and slice capacity restrictions.

### Part 5 — Parallel Reconstruction

Discuss independent postings lists, bounded workers and workload balancing.

### Part 6 — Profiling and Fast Paths

Show how CPU profiling motivated specialized integer decoding.

### Part 7 — Removing Redundant Work

Describe compact planning and exact-capacity serialization.

### Part 8 — Reliability

Explain checksums, defensive parsing, fuzz testing and safe file publication.

### Part 9 — Final Results

Present measured storage size, loading latency, allocations and ranking-equivalence results.

Clearly distinguish direct unmarshalling, filesystem loading and complete application execution.

### Conclusion

Discuss how optimization moved the dominant bottleneck from storage reconstruction to ranking initialization.

Introduce the next article on persistent search services.

## 28. Personal Engineering Takeaways

- Establish a baseline before optimizing.
- Exploit knowledge about the data representation.
- Reduce unnecessary work before introducing more concurrency.
- Use allocation profiles to identify memory overhead.
- Use CPU profiles to locate actual hot paths.
- Treat benchmark variability as meaningful.
- Preserve correctness through differential testing.
- Understand the difference between component latency and application latency.
- Prefer simple measured improvements over speculative complexity.
- Avoid declaring superiority over other systems without equivalent comparative benchmarks.

## 29. Reference Note

The references in these study notes are recommended primary readings and further-study materials associated with today's implementation topics.

They are not a claim that every linked resource was personally read during Day 7.
