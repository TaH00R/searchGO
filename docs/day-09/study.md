# Day 9 study notes

These are study topics covered during the implementation discussion and suggested reference material, not a claim that every linked source was personally read.

| Topic | What to understand | Reference |
|---|---|---|
| Embedded files | Compile static assets into a binary; expose a sub-filesystem | [Go embed](https://pkg.go.dev/embed), [io/fs](https://pkg.go.dev/io/fs) |
| HTTP routing | Method-specific patterns, exact root `{$}`, 404 vs 405 | [Go net/http](https://pkg.go.dev/net/http) |
| Browser requests | Promises, fetch, response JSON and status handling | [MDN Fetch](https://developer.mozilla.org/en-US/docs/Web/API/Fetch_API) |
| Cancellation | AbortController, request context and stale-response guards | [MDN AbortController](https://developer.mozilla.org/en-US/docs/Web/API/AbortController), [Go context](https://pkg.go.dev/context) |
| DOM safety | Construct nodes with textContent; validate link schemes | [MDN textContent](https://developer.mozilla.org/en-US/docs/Web/API/Node/textContent) |
| Prefix lookup | Sorted vocabulary, lower bound, bounded scan | [Go sort](https://pkg.go.dev/sort), [Stanford IR book](https://nlp.stanford.edu/IR-book/) |
| Boolean retrieval | Union within a group, intersection between groups | [Stanford IR book](https://nlp.stanford.edu/IR-book/) |
| Relevance | BM25 IDF, rare expansion terms, frequency-aware selection | [Stanford IR book](https://nlp.stanford.edu/IR-book/) |
| Autocomplete | Debounce, independent cancellation, combobox keyboard behavior | [WAI combobox pattern](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/) |
| Timing | Monotonic browser time, PerformanceObserver, percentiles | [MDN Performance API](https://developer.mozilla.org/en-US/docs/Web/API/Performance_API) |

## Key lessons for the blog

1. A fast backend does not prove a fast browser interface. Measure across the boundary rather than reporting the engine timer as user latency.
2. Single-threaded JavaScript can still have asynchronous races: older requests may finish later. Cancellation plus generation checks protects the latest result.
3. A hash map handles exact terms well but a sorted vocabulary supports prefix ranges efficiently without changing the disk format.
4. Expanding a term into a flat AND list changes its meaning. Group the alternatives and select top K only after filtering eligible documents.
5. BM25's rare-term weighting is useful for intentional queries but can hurt speculative completions. The initial prefix search lost nine of ten intended top results; frequency filtering restored them for the tested query.
6. A seemingly harmless static route broke a server contract. Existing regression tests caught it; explicit routes fixed it instead of weakening the test.
7. A 200-query warm-cache run demonstrates a workload, not a universal latency guarantee. Keep raw results and distinguish query-to-DOM from paint.

## Suggested blog outline

From CLI to browser; why request cancellation matters; binary search for incomplete words; the ranking regression; repairing it with document frequency; autocomplete; measuring the complete request; lessons and limitations.
