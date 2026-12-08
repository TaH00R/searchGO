# Day 9 — Search UI and query architecture

```mermaid
flowchart TD
    B[Browser: embedded HTML CSS JS] --> S[GET /search]
    B --> A[GET /suggest]
    S --> E[Current engine snapshot]
    A --> E
    E --> V[Sorted immutable vocabulary + document frequencies]
    E --> Q[Query analyzer]
    Q --> X[Bounded frequency-aware expansion]
    V --> X
    X --> R[Adaptive retrieval or grouped reference AND]
    R --> I[Immutable inverted index]
    R --> H[Results + plan + timings]
    V --> C[Ranked term suggestions]
```

## Boundaries

| Component | Responsibility |
|---|---|
| `internal/query` | Vocabulary, frequency-ranked prefix lookup, bounded expansion |
| `internal/retrieval/grouped.go` | Group OR unions, AND intersections, scoring and top-K selection |
| `internal/app/search` | Snapshot-local vocabulary, query analysis, dispatch, enrichment and suggestions |
| `internal/app/server` | Search/suggestion HTTP endpoints, admission and explicit asset routing |
| `internal/webui` | Embedded frontend and safe client-side rendering |

Vocabulary is constructed from the loaded index, not serialized into SGIDX. Reload publishes the engine and vocabulary together. Prefix lookup costs O(log V + K) for alphabetical lookup; ranked lookup scans M matching terms and keeps bounded top K, O(log V + MK) worst case. The broad-range scan is not constant time.

Grouped AND computes `new AND (york OR yorkers)` rather than requiring every alternative. Top-K selection follows Boolean filtering. Scores are additive across unique expanded terms; comparable-frequency alternatives can still distort relevance. Exact queries preserve existing ranking strategies; the UI conservatively disables DAAT in AND mode and restricts pruning strategies to BM25 OR with non-exact counts.

Browser search and suggestions each track a controller and generation. Cancellation is cooperative on the server; a stale response must not mutate current UI state. The suggestion delay is not part of submitted-search timing. `textContent` and HTTP(S) URL validation prevent indexed titles from becoming executable markup or unsafe links.

## Known limits

Suggestions are derived from analyzed vocabulary, not a phrase model; frequency does not guarantee contextual relevance. No positional phrase semantics. Expanded search is automatic for unknown terms meeting the threshold, not a separately exposed exact-only toggle. Dedicated multi-group differential tests and reload/suggestion integration tests remain useful follow-ups. No claim that every cancellation path has been automated and verified.
