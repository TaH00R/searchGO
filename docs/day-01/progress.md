# Day 1 — Sequential crawler

## Implementation
The first milestone was a complete sequential crawl pipeline, not a search engine yet. HTTP fetching, HTML traversal, relative URL resolution, conservative URL normalization, FIFO frontier and a seen set formed the discovery loop. Robots rules and origin pacing constrained requests. SHA-256 content hashes prevented duplicate storage; buffered JSONL decoupled acquisition from later indexing.

## Verification
Frontier, robots and storage tests passed. A live run stored 100 documents: 588 discovered, 101 attempted and downloaded, one duplicate, zero failures, blocked or empty pages. Downloaded 2,901,916 bytes in 205.15 seconds (0.49 stored pages/s).

## Engineering lesson
Network politeness dominates sequential throughput. A discovered URL is not an indexed document. URL identity and content identity are different deduplication problems. Keep links from duplicate pages available for discovery.

## Blog angle
From a URL to a searchable corpus: explain the crawl loop, why BFS is useful, and why the first successful crawl matters more than raw speed.

## Evidence note
Reconstructed from project conversations and developer-reported test/benchmark logs. Hardware for reported local benchmarks: Windows amd64, Intel Core i5-13420H.

[Study notes](study.md) · [Roadmap](../roadmap.md)
