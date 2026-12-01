# Crawler benchmarks

Run these PowerShell commands from the repository root. Benchmarks are colocated with the packages they exercise.

```powershell
go test ./internal/crawler -run '^$' -bench '^BenchmarkCrawler(Local|Network)$' -benchmem
go test ./internal/crawler -run '^$' -bench '^BenchmarkCrawlerBackends$/sqlite/workers_8$' -benchtime=1x -benchmem
go test ./internal/frontier -run '^$' -bench '^BenchmarkFrontierPushBatch$' -benchtime=1x -benchmem
```

The local and network fixtures use 64 local HTTP origins with 32 pages each and compare 1, 8, 16, 32, and 64 workers. The network fixture adds 10 ms of latency. The backend benchmark compares SQLite and memory. The frontier package also contains benchmarks for task lifecycle, batch acknowledgement, claiming, seen lookups, and scheduling at scale.

## Historical measurements

These local runs used Windows on an Intel Core i5-13420H with 2,048 documents per crawl.

| Milestone | Workers | Pages/sec |
| --- | --- | ---: |
| Initial SQLite baseline | 16 | 313.1 |
| SQLite with durable group commits | | 1,209 |
| SQLite with batched claiming | | 3,364 |
| Final SQLite runs | 8 / 16 / 32 | 2,979 / 3,010 / 392.3 |
| Memory frontier median | 8 | 27,919 |

SQLite measurements varied substantially between repetitions. Isolated scheduling throughput dropped to roughly 604 tasks/sec at 50,000 frontier tasks. An experimental scheduling index showed no convincing benefit and was dropped.

These figures describe local fixtures. Public-web throughput and production readiness still need evaluation. Scheduler redesign, the 32-worker result, managed-corpus benchmarking, further optimization, and recovery from abrupt process termination remain open.
