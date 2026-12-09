#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/../.."
root=$PWD
shared=$root/data/benchmarks/shared
scifact=$root/data/benchmarks/scifact
out=$root/benchmarks/results/linux/phase-a-$(date +%Y%m%d-%H%M%S)
mkdir -p "$out"
trap 'status=$?; find "$out" -maxdepth 1 -type f -name "*.txt" -printf "%f\0" | tar -czf "$out.tar.gz" -C "$out" --null -T -; echo "Results: $out.tar.gz (exit=$status)"' EXIT
export SEARCH_BENCH_CORPUS=$root/data/ag-news.jsonl
export SEARCH_BENCH_INDEX=$root/data/index/ag-news.gob
export LC_ALL=C
bash "$root/benchmarks/comparison/shared/prepare.sh"
{
 date -Iseconds; uname -a; lscpu; free -h; go version; rustc --version; java -version; git rev-parse HEAD; git status --short; sha256sum "$shared/ag-news-tokens.jsonl" "$shared/queries.tsv"; cat /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
} > "$out/environment.txt" 2>&1
go run ./benchmarks/comparison/shared/relevance "$scifact" "$out"
python - "$shared/ag-news-tokens.jsonl" "$out/scifact.jsonl" "$out" <<'PY'
import json,sys,pathlib
for src,name in zip(sys.argv[1:3],['ag-news','scifact']):
 with open(src) as f, open(pathlib.Path(sys.argv[3])/(name+'.tsv'),'w') as o:
  for line in f:
   d=json.loads(line); assert all(t and not any(c.isspace() for c in t) and len(t)<=255 for t in d['tokens']); o.write(str(d['id'])+'\t'+' '.join(d['tokens'])+'\n')
PY
cd "$root/benchmarks/comparison/tantivy"
cargo build --release --locked 2>&1 | tee "$out/tantivy-compile.txt"
rb=$PWD/target/release/tantivy-bench
cd "$root/benchmarks/comparison/lucene"
cp="$HOME/.m2/repository/org/apache/lucene/lucene-core/10.3.2/lucene-core-10.3.2.jar:$HOME/.m2/repository/org/apache/lucene/lucene-analysis-common/10.3.2/lucene-analysis-common-10.3.2.jar"
mkdir -p "$out/classes"
javac -cp "$cp" -d "$out/classes" PhaseA.java 2>&1 | tee "$out/lucene-compile.txt"
java_run(){ java -Xms64m -Xmx2g -cp "$out/classes:$cp" PhaseA "$@"; }
cd "$root/benchmarks/comparison/bleve"
go test -run '^$' . 2>&1 | tee "$out/go-compile.txt"
go test -run '^$' -bench '^BenchmarkPhaseATopK$' -benchmem -benchtime=2s -count=5 | tee "$out/searchgo-topk.txt"
go test -run '^TestPhaseAMixed$' -v -count=1 | tee "$out/searchgo-mixed.txt"
for round in {1..5}; do
 "$rb" build "$shared/ag-news-tokens.jsonl" "$shared/queries.tsv" "$out/tantivy-$round" | tee -a "$out/tantivy-build.txt"
 java_run build "$out/ag-news.tsv" "$shared/queries.tsv" "$out/lucene-$round" | tee -a "$out/lucene-build.txt"
done
for round in 1 2 3; do
 "$rb" bench "$shared/ag-news-tokens.jsonl" "$shared/queries.tsv" "$out/tantivy-$round" | tee "$out/tantivy-mixed-$round.txt"
 java_run bench "$out/ag-news.tsv" "$shared/queries.tsv" "$out/lucene-$round" | tee "$out/lucene-bench-$round.txt"
 # Lucene sequential included in each process; retain all rounds separately.
done
"$rb" build "$out/scifact.jsonl" "$out/scifact-queries.tsv" "$out/tantivy-scifact" | tee "$out/tantivy-scifact-build.txt"
java_run build "$out/scifact.tsv" "$out/scifact-queries.tsv" "$out/lucene-scifact" | tee "$out/lucene-scifact-build.txt"
"$rb" relevance "$out/scifact.jsonl" "$out/scifact-queries.tsv" "$out/tantivy-scifact" | tee "$out/tantivy-hits.txt"
java_run relevance "$out/scifact.tsv" "$out/scifact-queries.tsv" "$out/lucene-scifact" | tee "$out/lucene-hits.txt"
for engine in tantivy lucene; do python "$root/benchmarks/comparison/shared/evaluate.py" "$out/scifact-ids.tsv" "$scifact/qrels/test.tsv" "$out/$engine-hits.txt" | tee "$out/$engine-relevance.txt"; done
