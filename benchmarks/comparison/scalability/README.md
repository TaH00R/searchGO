# SearchGO scalability benchmark

The preparation, build, HTTP runner, and correctness scripts are reconstructions. Run them from the repository root on Linux.

```sh
suite=benchmarks/comparison/scalability
python3 "$suite/prepare.py"
bash "$suite/build-linux.sh"
bash "$suite/run-linux.sh"
```

Preparation requires Python 3, Hugging Face `datasets`, network access to the dataset, and enough disk space for all five JSONL files. It streams the train split in source order at a pinned revision. Each larger file starts with the exact bytes of every smaller prefix. For a small corpus, use `--output-dir DIR --limit N`. This emits the standard sizes up to N plus the N-document prefix. Use a fresh directory for each preparation.

The shell scripts build binaries from the current checkout using the Go toolchain specified in `go.mod`. Both use `flock` to serialize access to the corpus directory. Set `DATA_DIR` to the preparation directory and `RESULTS_DIR` to the parent for fresh build and HTTP result directories. The defaults are `data/benchmarks/scalability` and `benchmarks/results/linux`. The build skips existing indexes. Pass `--rebuild` to replace each index after its replacement builds with the expected document count.

Building requires GNU time at `/usr/bin/time` and a systemd user manager with the cgroup v2 memory controller delegated. Each indexer gets a hard RAM cap sized above its historical peak RSS, a 1 GiB swap cap, and a preflight check for another 1 GiB of available host RAM. These limits are reconstruction choices. A failed build retains its diagnostic log.

The HTTP runner requires curl and readable Linux `/proc/PID/smaps_rollup`. It uses loopback port 18080 by default (`PORT` overrides it), 64 concurrent search slots, and the server's default query timeout. Each size runs BM25 top-10 searches in AND and OR modes with both exact-count settings. The shared load client warms each round and measures three 3-second rounds at each of 1, 4, 12, 24, and 48 workers. Logs include HTTP errors and latency percentiles for successful requests. Resident-memory snapshots bracket the timed workloads. The runner then checks correctness before advancing to the next size.

The recovered logs establish the corpus sizes, build commands, worker sweep, and timing profiles. They omit query text and order, corpus hashes, and a correctness report. The bundled `queries.txt` restores the original 16 queries in experiment order from the recovered setup. Supply `QUERIES=/path/to/queries.txt` to run another ordered set of 16 UTF-8 lines. Each run saves its query text and exact request URLs. The historical 1M server initially hit the SGIDX file-size limit and succeeded on retry. A checkout with a lower loader limit will fail readiness at that size. [Recovered logs](../../results/linux/scalability/)

To check a running server independently, use `python3 "$suite/correctness.py" --base-url http://127.0.0.1:18080`. Use the same `--queries FILE` as the timed run. The checker compares ordered document IDs, finite BM25 scores (relative tolerance 1e-9, absolute tolerance 1e-12), and every count marked exact against exhaustive reference results. A non-exact request permits an exact answer. The option probes exercise the planner and verify rejection of invalid parameters. Errors and timeouts fail the check.
