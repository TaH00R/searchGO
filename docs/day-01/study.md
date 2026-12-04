# Day 1 — Study: Sequential crawler

> Reading record: roadmap recommendations and supplementary references are distinguished from confirmed learning discussions. Do not present every listed source as personally read. Links are reference pointers, not freshly verified.

## Concepts and references
HTTP requests, status codes, DNS, URL resolution, HTML DOM traversal (DFS), frontier traversal (BFS), sets, hashing and robots exclusion.

The learning conversation explicitly covered Go HTTP, net/url, x/net/html and link extraction. The original roadmap recommended Stanford IR chapters 19 and 20.1; completion of those readings was not recorded.

- [Introduction to Information Retrieval, chapters 19–20](https://nlp.stanford.edu/IR-book/) — web characteristics and crawling.
- [net/http](https://pkg.go.dev/net/http) — clients, response bodies and timeouts.
- [net/url](https://pkg.go.dev/net/url) — Parse and ResolveReference.
- [x/net/html](https://pkg.go.dev/golang.org/x/net/html) — DOM nodes and traversal.
- [crypto/sha256](https://pkg.go.dev/crypto/sha256) — content identity.
- [JSON Lines](https://jsonlines.org/) — streaming corpus format.

## Apply the theory
BFS chooses discovery order; DFS walks a page tree. A URL set prevents repeat visits, while a content hash detects identical extracted text across URLs. Close response bodies and enforce a body limit.

## Blog preparation
Explain the concept in your own words, show a small example, connect it to the implementation, and cite the sources you actually consulted.

[Progress](progress.md)
