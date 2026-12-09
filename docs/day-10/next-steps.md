# After Day 10

## Release candidate

- Verify root module cleanup and rerun regression checks; record a clean commit and source checksums.
- Finish browser automation, security review, release binaries and documentation review before tagging.
- Keep Windows results as a separate baseline. On CachyOS rerun SearchGO and compare Tantivy, Lucene and applicable HTTP services on the same OS and workloads. Do not combine cross-OS ratios.
- Investigate Bleve field statistics and evaluate broader judged corpora.

## Later: memory and scale

Profile heap and resident memory first. Evaluate compact metadata and string arenas, packed ranking structures, memory mapping and lazy decoding, then bounded postings caches and compression. Compare against the frozen v1 baseline, including p99, RSS, startup, index size and relevance. Test 120k then million-document corpora as hardware permits. Incremental indexing and segment merging are future features, not current capabilities.
