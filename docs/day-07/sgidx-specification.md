# SGIDX v1 — Binary Index Format Specification

**Project:** SearchGO  
**Format:** SGIDX  
**Version:** 1  
**Implementation:** Go  
**Status:** Implemented and tested

## 1. Overview

SGIDX is a compact, deterministic binary serialization format designed for SearchGO's inverted index.

Its design prioritizes:

- Compact storage.
- Fast reconstruction.
- Low allocation overhead.
- Deterministic serialization.
- Data integrity.
- Defensive decoding.
- Compatibility with existing ranking algorithms.

SGIDX stores document metadata, analyzer configuration, a compressed term dictionary and compressed postings lists.

It does not currently store original document bodies or precomputed Block-Max ranking metadata.

## 2. File Layout

| Section | Description |
|---|---|
| Header | Fixed-width file metadata |
| Configuration | Document analyzer configuration |
| Documents | Document URLs, titles and lengths |
| Dictionary | Front-coded vocabulary |
| Postings | Delta-varint encoded postings lists |
| Footer | CRC32C checksum |

The sections are contiguous and ordered.

All section offsets are measured in bytes relative to the beginning of the file.

## 3. Binary Conventions

- Fixed-width header integers use little-endian byte order.
- Variable-width unsigned integers use base-128 varint encoding.
- Strings use byte-length prefixes followed by their original bytes.
- Boolean values occupy one byte.
- Document IDs are unsigned 32-bit integers.
- Posting frequencies are unsigned 32-bit integers.
- Section offsets and lengths are unsigned 64-bit integers.
- There is no required alignment padding between sections.

## 4. File Header

The SGIDX v1 header occupies exactly 128 bytes.

### Magic Signature

ASCII representation:

`SGIDX\0\0\0`

Hexadecimal representation:

`53 47 49 44 58 00 00 00`

### Header Fields

| Offset | Size | Type | Field |
|---:|---:|---|---|
| 0 | 8 | Bytes | Magic signature |
| 8 | 4 | uint32 | Format version |
| 12 | 4 | uint32 | Header size |
| 16 | 4 | uint32 | Format flags |
| 20 | 4 | uint32 | Reserved |
| 24 | 8 | uint64 | Document count |
| 32 | 8 | uint64 | Term count |
| 40 | 8 | uint64 | Posting count |
| 48 | 8 | uint64 | Configuration offset |
| 56 | 8 | uint64 | Configuration length |
| 64 | 8 | uint64 | Document section offset |
| 72 | 8 | uint64 | Document section length |
| 80 | 8 | uint64 | Dictionary offset |
| 88 | 8 | uint64 | Dictionary length |
| 96 | 8 | uint64 | Postings offset |
| 104 | 8 | uint64 | Postings length |
| 112 | 8 | uint64 | Footer offset |
| 120 | 8 | uint64 | Complete file size |

### Version 1 Requirements

- Format version must equal 1.
- Header size must equal 128.
- Flags must equal zero.
- Reserved field must equal zero.
- All sections must be contiguous.
- Sections must remain within file boundaries.
- Footer size must equal four bytes.
- Declared file size must match the input size.
- Counts must be consistent with encoded data.

Unsupported versions and flags are rejected.

## 5. Configuration Section

Stores the analyzer configuration used during indexing.

| Field | Encoding |
|---|---|
| RemoveStopWords | Boolean byte |
| EnableStemming | Boolean byte |
| MaxTokenLength | uint64 varint |
| MaxDocumentSize | uint64 varint |

Persisting this configuration ensures queries are analyzed using compatible processing settings.

The configuration section for the tested AG News index occupies eight bytes.

## 6. Document Section

Documents are serialized in document ID order.

Document IDs are implicit and correspond to their positions in the document table.

Each document contains:

| Field | Encoding |
|---|---|
| URL length | uint32 varint |
| URL | Raw bytes |
| Title length | uint32 varint |
| Title | Raw bytes |
| Document length | uint32 varint |

Document length represents the processed token count.

The document section does not contain original article bodies.

During reconstruction, document strings are copied into shared backing storage to reduce individual allocations.

## 7. Dictionary Section

The vocabulary is stored in strictly increasing lexicographic order.

Consecutive terms are compressed using front coding.

Each dictionary entry contains:

| Field | Encoding |
|---|---|
| Shared prefix length | uint32 varint |
| Suffix length | uint32 varint |
| Suffix | Raw bytes |
| Posting count | uint32 varint |
| Encoded postings length | uint64 varint |

### Front-Coding Example

Original terms:

- compute
- computer
- computing

Encoded representation:

| Term | Prefix length | Suffix |
|---|---:|---|
| compute | 0 | compute |
| computer | 7 | r |
| computing | 6 | ing |

The reconstructed term consists of the specified prefix from the preceding term followed by the stored suffix.

### Dictionary Validation

The decoder rejects:

- Empty terms.
- Invalid prefix lengths.
- Duplicate or unsorted terms.
- Zero-length postings lists.
- Invalid posting references.
- Excessive reconstructed term lengths.
- Inconsistent posting totals.
- Unexpected trailing bytes.

Posting offsets are implicit and reconstructed from cumulative encoded postings lengths.

The first posting list begins at relative offset zero within the postings section.

## 8. Postings Section

Each term's postings list is stored independently.

A posting consists of:

| Field | Encoding |
|---|---|
| Document ID gap | uint32 varint |
| Term frequency | uint32 varint |

### Delta Encoding Example

Original postings:

| Document ID | Frequency |
|---:|---:|
| 100 | 2 |
| 105 | 1 |
| 108 | 3 |
| 130 | 1 |

Encoded integer pairs:

| Gap | Frequency |
|---:|---:|
| 100 | 2 |
| 5 | 1 |
| 3 | 3 |
| 22 | 1 |

Corresponding bytes:

`64 02 05 01 03 03 16 01`

Each list begins with a previous document ID of zero.

The first gap may equal zero when the initial posting refers to document zero. Subsequent gaps must be strictly positive.

Frequencies must be positive.

### Reconstruction

The decoder reconstructs absolute document IDs by cumulatively adding gaps.

Document ID overflow, invalid ordering, out-of-range document IDs and invalid frequencies are rejected.

## 9. Variable-Length Integer Encoding

Each varint byte contains seven data bits and one continuation bit.

The continuation bit indicates whether another byte follows.

| Integer range | Encoded bytes |
|---|---:|
| 0–127 | 1 |
| 128–16,383 | 2 |
| 16,384–2,097,151 | 3 |
| 2,097,152–268,435,455 | 4 |
| 268,435,456–4,294,967,295 | 5 |

A uint32 varint must not exceed five bytes.

The fifth byte must not contain more than four data bits.

The decoder detects truncated and overflowing values.

## 10. Checksum Footer

The final four bytes contain a little-endian CRC32C checksum.

Algorithm: CRC-32C, Castagnoli polynomial.

The checksum covers every preceding byte, including the header and all sections.

The checksum does not include the footer itself.

Known reference vector:

- Input: `123456789`
- CRC32C: `E3069283`

CRC32C detects accidental data corruption. It is not a cryptographic signature or authentication mechanism.

## 11. Resource Limits

The default SGIDX reader enforces the following limits:

| Resource | Default maximum |
|---|---:|
| Serialized file size | 256 MiB |
| Documents | 2,000,000 |
| Terms | 2,000,000 |
| Postings | 32,000,000 |
| Individual reconstructed term | 64 KiB |
| Cumulative reconstructed term bytes | 64 MiB |

The limits can be overridden through BinaryLoadLimits.

Count and length validation occurs before major allocations where applicable.

These limits reduce the risk of excessive memory consumption from malformed files, but do not constitute a complete application-wide memory budget.

## 12. Reconstruction Architecture

The loading sequence is:

1. Read and validate the header.
2. Validate declared resource requirements.
3. Read the remaining file.
4. Verify the checksum.
5. Decode analyzer configuration.
6. Reconstruct document metadata.
7. Reconstruct dictionary entries.
8. Select a worker count.
9. Partition postings reconstruction.
10. Decode postings into a shared contiguous arena.
11. Construct the term map.
12. Return the reconstructed inverted index.

### Adaptive Worker Selection

The implementation considers:

- Posting count.
- Number of terms.
- Current GOMAXPROCS setting.

The automatic worker count is capped at eight.

The preliminary workload threshold is approximately 200,000 postings per worker.

Small workloads use sequential decoding.

### Compact Planning

Workers receive contiguous term ranges and disjoint postings arena ranges.

Auxiliary planning storage scales with the number of workers rather than the vocabulary size.

The map is populated after all workers complete.

## 13. Serialization Architecture

The writer performs the following operations:

1. Encode analyzer configuration.
2. Calculate document section size.
3. Sort terms and construct dictionary entries.
4. Calculate compressed postings sizes.
5. Calculate dictionary section size.
6. Construct the header.
7. Allocate the final serialized output buffer.
8. Encode sections directly into the buffer.
9. Append the checksum.
10. Verify the final file size.

Serialization is deterministic for an unchanged valid index and configuration.

The index must not be mutated concurrently during serialization.

## 14. AG News Reference Layout

| Section | Offset | Length |
|---|---:|---:|
| Header | 0 | 128 |
| Configuration | 128 | 8 |
| Documents | 136 | 2,694,158 |
| Dictionary | 2,694,294 | 325,288 |
| Postings | 3,019,582 | 4,588,533 |
| CRC32C footer | 7,608,115 | 4 |
| Total | — | 7,608,119 |

Corpus:

- 60,000 documents.
- 48,514 terms.
- 1,973,542 postings.

Serialized size: approximately 7.256 MiB.

## 15. Persistence API

| API | Purpose |
|---|---|
| `sgidx.MarshalBinary` | Serialize an index into memory |
| `sgidx.UnmarshalBinary` | Reconstruct an index from memory |
| UnmarshalBinaryWithLimits | Decode with custom resource limits |
| `sgidx.SaveBinary` | Serialize to an io.Writer |
| `sgidx.LoadBinary` | Reconstruct from an io.Reader |
| LoadBinaryWithLimits | Reader-based decoding with custom limits |
| `persistence.SaveFile` | Publish an index to a filesystem path |
| `persistence.LoadFile` | Load an index from a filesystem path |
| `persistence.LoadAuto` | Automatically detect the storage format |
| DetectFormat | Inspect the format signature |
| ResolveIndexFormat | Resolve CLI output format |

## 16. Backward Compatibility

Files containing the complete SGIDX magic signature are decoded as SGIDX.

Other files are treated as legacy GOB candidates.

A detected SGIDX file that fails validation is not silently retried as GOB.

GOB compatibility is intended for trusted legacy indexes.

Recognized filename extensions:

- `.sgidx`
- `.gob`

Loading is based on file contents.

## 17. Filesystem Publication

The file writer uses a temporary file in the destination directory.

The temporary file is written, synchronized and closed before publication through rename.

If serialization or writing fails, the existing destination is not deliberately truncated.

Temporary-file cleanup is attempted on ordinary failures.

This approach improves replacement safety but does not guarantee universal atomicity or crash durability on every operating system and filesystem.

## 18. Future Format Considerations

Potential future extensions include:

- Persisted Block-Max metadata.
- Memory-mapped loading.
- Lazy postings reconstruction.
- Segment-based storage.
- Incremental index updates.
- Skip structures.
- Positional postings.
- Alternative integer compression schemes.
- Stored document text.
- Per-section integrity checks.

These features are not part of SGIDX v1.

Any incompatible binary representation must introduce an appropriate format version or supported feature flag.
