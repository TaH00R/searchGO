# Day 3 — Reliability and persistence

## Implementation
Added bounded retries, exponential backoff and jitter, Retry-After parsing, eligible-time scheduling and requeueing. Refactored crawler components into separate packages. Introduced persistent SQLite frontier and JSONL corpus recovery mechanisms, with grouped commits to reduce transaction overhead.

## Verification
Retry status, backoff, jitter, Retry-After (seconds, dates, invalid, overflow, past) and frontier eligibility/requeue tests passed. A recorded SQLite eight-worker benchmark processed 2,048 local pages at roughly 926–1,221 pages/s across three reported runs. This is a different backend/workload from Day 2 and should not be treated as a direct regression measurement.

## Remaining evidence
A full interrupted live crawl and successful 10,000-document acquisition were not established by the available logs. Recovery mechanisms are implemented; stronger crash-injection evidence remains desirable.

## Blog angle
A crawler must survive transient failures and restarts. Explain retry eligibility, why jitter matters, and the durability/throughput tradeoff of persistent queues.

## Evidence note
Reconstructed from project conversations and developer-reported test/benchmark logs. Hardware for reported local benchmarks: Windows amd64, Intel Core i5-13420H.

[Study notes](study.md) · [Roadmap](../roadmap.md)
