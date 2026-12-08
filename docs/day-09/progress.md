# Day 9 — Browser search and query expansion

Date: 2026-12-08. The objective was to turn the persistent Day 8 HTTP engine into a usable browser search application without changing the snapshot format or extending the ten-day schedule.

## Implementation

- Embedded HTML, CSS and JavaScript into the Go server using `embed.FS` and `http.FileServer`. The search UI is separate from the crawler dashboard.
- Built asynchronous search using the existing `/search` API, safe DOM construction, HTTP(S)-only result links and empty/error states.
- Added AbortController and generation counters for latest-request-wins behavior; suggestions use independent cancellation and a 120 ms debounce.
- Added an immutable sorted vocabulary with binary-search prefix lookup, document frequencies and ranked completions. Vocabulary construction belongs to engine initialization so it follows snapshot reloads.
- Added grouped expansion for missing analyzed terms of at least three characters, at most eight alternatives per term and a budget of 64 expanded alternatives. Exact terms retain their normal retrieval path. Expanded AND uses grouped reference retrieval; expanded OR delegates to the existing flat OR path.
- Added `expanded` and `query_groups` to search responses and `/suggest` for term autocomplete. The UI exposes ranking, query mode, strategy, result limit and exact-count controls plus an execution-plan inspector.
- Fixed a route regression: the method-specific catch-all `GET /` caused disabled administrative reload requests to return 405 rather than 404. Explicit root and asset routes restored the original behavior; `TestReloadDisabled` passed.

## Relevance debugging

The initial alphabetical expansion of `new yor` produced eight alternatives, including rare names and concatenated terms. Additive BM25 scoring gave these rare alternatives disproportionately high scores. Only one of the top ten documents overlapped with `new york`.

The fix ranks completions by document frequency with deterministic lexical ties and retains candidates whose frequency is at least ceil(highest frequency / 10). This is a heuristic, not a general relevance guarantee. The observed query reduced to `new AND york`: 3,109 matches, identical top ten IDs, order and scores, and 0.5047 ms engine time. `york` appeared in 3,117 documents in the vocabulary. Suggestions independently discard terms occurring in fewer than two documents in the final proposed frontend iteration.

## Measured results

The warm browser workload used 20 warmups and 200 sequential searches cycling ten exact/prefix queries on localhost, with 60,000 AG News documents and 48,514 vocabulary terms. Mean 3.461 ms, median 3.3 ms, P95 4.7 ms, P99 5.3 ms, maximum 6.6 ms; all 200 completed under 20 ms. This demonstrates the original latency target for this workload, not universal performance or paint latency.

See [benchmarks](benchmarks.md) for methodology and raw figures.

## Validation status

Confirmed in user terminal logs: original vocabulary tests and race check, updated query tests and race check, 97.7% query statement coverage after frequency-aware changes, repository-wide regression after autocomplete backend, and successful server builds. The full race suite and vet passed after the routing fix, before the final autocomplete/frontend additions. Browser functionality was reported working and 200 measured requests completed without failure.

Final proposed grouped intersection, engine prefix/suggestion concurrency and asset-routing tests have not yet been confirmed as compiled or passed. Repeat repository-wide race, vet and build checks on the final revision. Automated browser interaction tests remain outstanding; the benchmark is not a full UI correctness suite.

## Scope

No new snapshot version, fuzzy matching, phrase/proximity search, true pagination, snippets or distributed crawling. The corpus is imported news, not a 60k-page live web crawl. AG News results can lack URLs; links are rendered only for valid HTTP(S) URLs. The ten-day release schedule is unchanged.
