# SearchGO roadmap

SearchGO is a single-machine search engine written in Go. The concurrent crawler is complete. It produces a JSONL corpus that the indexer will read. The release target is 50,000 unique indexed documents searchable from a browser.

## Completed

- Crawl from multiple seed origins using a bounded worker pool. Each origin gets its own request pacing and robots.txt checks.
- Limit crawl depth, discovered URLs, attempts and stored pages. Skip URLs already seen and store one document per distinct text hash.
- Report crawl progress and flush accepted documents on shutdown.
- Exercise the crawler against local HTTP servers, including cycles, duplicate content, blocked requests, cancellation and storage failures. Compare worker counts with and without simulated network latency.

- Resume SQLite crawls using the persisted frontier, document IDs, and hashes. Reconcile documents synchronized before a task acknowledgement. Bound retries, apply per-origin discovery budgets, and filter URL traps.

## Next up

**Finish crawler validation (Day 3.9).** Interactive CLI controls and the local browser dashboard have been implemented (Days 3.7–3.8); the user reported passing full regression and race tests and vet on Go 1.26. Day 3.9 adds redirect handling, dashboard fixes, a forced-process recovery test and a corpus validator; verify these new changes and collect the target corpus. Dedicated managed-corpus performance measurements and large-frontier scheduling improvements remain deferred.

**Build the corpus.** Collect 5,000 to 10,000 documents from permitted sources for the first indexing runs. Track source permissions and keep separate counts for live pages and licensed imports. Check the extracted text for encoding errors and repeated navigation before scaling up.

**Build and persist the index.** Stream JSONL through a shared tokenizer for documents and queries. Write term frequencies, document lengths and sorted postings. Check AND/OR results against a small hand-built corpus, then index 10,000 documents. At 25,000 documents, measure build memory and verify that loading a saved index gives the same results as a fresh build.

**Rank results.** Implement BM25 with stable tie-breaking. Check scores by hand on a small corpus and compare top-K results with a full sort. Start with 30 labeled queries, then grow the set to at least 50 and hold some back for evaluation. Use MRR@10 and nDCG@10 to decide whether changes such as title weighting improve ranking.

**Ship browser search.** Serve the saved index through a local HTTP API and a keyboard-accessible search page. Include titles, URLs, snippets and pagination. Test empty queries, invalid inputs and safe rendering of crawled text.

## Release checks

- Rebuild the index from a clean checkout and search at least 50,000 unique documents. Publish the corpus provenance and setup instructions.
- Record crawl throughput, index build time, index size, peak memory and query latency at p50, p95 and p99. The initial query target is a warm p95 under 100 ms at 10 queries per second.
- Publish raw benchmark results with the hardware, Go version, corpus and workload. Include a one-worker crawl baseline and held-out relevance scores.
- Run the full test suite and race detector, document known limitations and tag the release.

Phrase search, link-based ranking and near-duplicate detection can follow once the baseline measurements show where they would help.

See the [architecture](architecture.md) for the crawl pipeline and proposed index format.
