# Day 3 — Study: Reliability and persistence

> Reading record: roadmap recommendations and supplementary references are distinguished from confirmed learning discussions. Do not present every listed source as personally read. Links are reference pointers, not freshly verified.

## Concepts and references
Retry classification, exponential backoff, jitter, HTTP Retry-After, persistent queues, transactions, idempotence and crash recovery.

Original roadmap readings:
- [Stanford IR, chapter 20.2](https://nlp.stanford.edu/IR-book/) — crawler architecture.
- [RFC 9309](https://www.rfc-editor.org/rfc/rfc9309.html) — robots exclusion.
- [Go profiling](https://go.dev/blog/pprof)

Supplementary references:
- [RFC 9110, Retry-After §10.2.3](https://www.rfc-editor.org/rfc/rfc9110.html#section-10.2.3)
- [SQLite transactions](https://www.sqlite.org/lang_transaction.html)
- [SQLite atomic commit](https://www.sqlite.org/atomiccommit.html)
- [AWS: exponential backoff and jitter](https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/)

## Apply the theory
Schedule retries for eligible times rather than sleeping inside a worker indefinitely. Persist enough state to recover safely; group commits trade durability granularity against write overhead. Do not retry every HTTP error.

## Blog preparation
Explain the concept in your own words, show a small example, connect it to the implementation, and cite the sources you actually consulted.

[Progress](progress.md)
