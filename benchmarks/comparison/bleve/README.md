# Remaining Windows benchmarks

Copy these files into `benchmarks/comparison/bleve/` alongside the already working `comparison_test.go`, `go.mod` and `go.sum`. They depend on the existing fixture, queries, require, makeOptions, makeBleveQuery and corpusDocument definitions. No production source changes. Do not replace the existing comparison file. The parallel test uses a distinct name and can coexist with the earlier parallel_test.go.

Run `powershell -ExecutionPolicy Bypass -File .\run-windows.ps1` from that directory. Add `-Quick` for shorter parallel runs or `-SkipRelevance` for an offline run. The runner stops on failures and leaves logs in its timestamped directory. Upload the resulting ZIP (or logs if a failure occurs). The script assumes the Windows amd64 machine, Go 1.27.1, Bleve v2.6.4 and existing race-capable C toolchain. SciFact download is from the official BEIR dataset list; archive MD5 is checked for reproducibility, not security. Existing sequential logs are copied if present, not rerun.

## Measurement definitions

- Parallel: 20 prepared workloads, exact totals and result counts verified on each operation; worker-local requests prepared before timing. `ns/op` is amortized, not request latency. Fixed engine order remains a potential thermal confound.
- Latency: closed-loop mixed workloads, 400 requests per worker, three rounds alternating order; includes per-request validation, excludes preparation and network; not open-loop service tail latency.
- Lifecycle: shared document processing outside timing; SearchGO adds documents and saves SGIDX; Bleve batches 1000 documents and closes its index. Includes different storage features and title metadata; logical file bytes, not filesystem allocation; warm open includes SearchGO ranker preparation, not first-query cost; no cache flushing. Neither measures complete ingestion from raw JSON.
- Memory: Windows process working set, private commit, Go live heap and process lifetime peak after GC, in fresh test processes for each sample run. Peak is not phase-specific, working set can include mapped files, and private commit is not resident private memory. Both libraries are linked into each executable; baseline is recorded. No claim of peak indexing memory.
- Ranking: checks SearchGO adaptive output against its reference strategy and captures Bleve explanations. This is diagnostic, not proof of equivalent scoring.
- Relevance: SciFact test judgments, shared title+body tokenization, OR BM25, top 100; macro-average nDCG@10 (exponential gain), MRR@10, Recall@100. Unjudged documents count as nonrelevant. No parameter tuning or native-analyzer comparison. One dataset is not universal relevance evidence.

The new Go files were formatted and inspected against SearchGO source but not compiled or executed with Go 1.27.1/Bleve in the authoring environment. Run quick mode first if desired. No external engine beyond Bleve is included.
