# Day 8 — Search service architecture

```mermaid
flowchart TD
    CLI[Search CLI] --> Engine[Persistent engine]
    HTTP[HTTP search] --> Admit[Admission controller]
    Admit --> Deadline[Request context and timeout]
    Deadline --> Snapshot[Atomic snapshot manager]
    Snapshot --> Engine
    Admin[Authenticated reload] --> Build[Load and initialize replacement]
    Build --> Snapshot
    Engine --> Analyze[Query analysis]
    Analyze --> Plan[Adaptive planner]
    Plan --> Ref[Reference BM25 / TF-IDF / Boolean]
    Plan --> DAAT[DAAT]
    Plan --> Prune[MaxScore / WAND / BlockMax]
    Ref --> Index[Immutable index]
    DAAT --> Index
    Prune --> Index
```

## Boundaries
| Package | Responsibility |
|---|---|
| `internal/app/search` | Persistent engine, query analysis, retrieval, enrichment, atomic snapshots, CLI wiring |
| `internal/app/server` | HTTP routes, configuration, admission, reload authentication, execution deadlines |
| `internal/retrieval` | Context-aware retrieval, reference baseline, planner, bounded top-k heap |
| `internal/app/loadtest` | Config, worker-local statistics, transport, report generation |
| `cmd/server`, `cmd/loadtest` | Command flags and application entry points |

## Request lifecycle
Validate request and options, obtain one snapshot, derive execution context, analyze terms, select strategy, execute and enrich, encode response with snapshot generation. Admission wraps the handler and releases its permit on exit. An execution timeout is not an end-to-end socket deadline; HTTP read/write timeouts are separate. The response timing fields are nanoseconds and observed zero values are not evidence of zero latency.

## Snapshot lifecycle
Load and validate the replacement before publication. Serialize reloads, then atomically store a new snapshot containing engine, generation and load time. A reader captures one snapshot and never mixes generations. Failed loads preserve the prior snapshot. Memory may transiently contain both engines during reload.

## Operational semantics
A full admission channel rejects new search requests immediately (503, Retry-After). Counters use atomic operations; individual counter reads need not form a transactionally consistent snapshot during live traffic. `completed` means admitted handler exited, not necessarily HTTP 200. `cancelled` tracks parent request cancellation; server-generated timeouts are not counted there. Keep administration on loopback; bearer token authentication alone is not a public deployment security policy.
