# Remaining engineering work

## Day 9 — Browser interface
Build a lightweight UI for the existing HTTP API, query controls, result cards, empty/error/overload states, accessible keyboard interaction, safe text rendering, responsive layout and a search timing display that does not label zero clock samples as instant results. Keep the backend as the source of truth. Decide on snippets and phrase semantics explicitly rather than implying support for positional phrase matching.

## Day 10 — Hardening and comparison
- [ ] Validate Windows clock behavior and use reliable latency instrumentation; do not report zero P50 as real latency.
- [ ] Repeat admission-capacity trials in randomized order; record CPU frequency, power mode, Go version, revision and GC behavior.
- [ ] Improve 100-client P95 (best measured 2.562 ms vs target <2 ms).
- [ ] Improve initialization (recent 14–19 ms vs target <5 ms).
- [ ] Measure warm query percentiles separately from parallel aggregate throughput.
- [ ] Profile TF-IDF and BM25 reference AND; optimize without losing independent correctness oracle.
- [ ] Evaluate cost-based adaptive planner on held-out workloads and larger corpora.
- [ ] Add bounded latency histograms and fixed-arrival-rate testing; record all-response latency in addition to successful latency.
- [ ] Compare with selected established engines under matched corpus, analyzer, scoring, count policy, K and hardware; include relevance evaluation.
- [ ] Confirm corpus provenance/license, release reproducibility, demo and security boundaries.

No external superiority claim is supported yet. These tasks are proposed, not completed. Avoid treating the ten-day schedule as evidence that every quality or scale objective has been reached.
