#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
root=$(git rev-parse --show-toplevel)
[[ -f suite_test.go && -f comparison_test.go ]]
export SEARCH_BENCH_CORPUS="$root/data/ag-news.jsonl" GOWORK=off CGO_ENABLED=1
export SEARCH_BENCH_BEIR="$root/data/benchmarks/scifact"
export SEARCH_BENCH_ENGINE=''
out="$root/benchmarks/results/linux/bleve-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$out"
trap 'tar -czf "$out.tar.gz" -C "$out" --wildcards "*.txt"; printf "\nLogs: %s.tar.gz\n" "$out"' EXIT
run() { local name=$1; shift; printf '\n=== %s ===\n' "$name"; "$@" 2>&1 | tee "$out/$name.txt"; }
{ date -Iseconds; uname -a; lscpu; free -h; findmnt -T .; go version; go env GOAMD64 CGO_ENABLED GOMAXPROCS; git rev-parse HEAD; git status --short; go list -m all; sha256sum "$SEARCH_BENCH_CORPUS"; cat /sys/devices/system/cpu/cpufreq/policy*/scaling_governor; } > "$out/environment.txt" 2>&1
printf '%s  %s\n' 8b74f01b8497cc297908e9660de42c22b385a15d489816535e2205cb89421328 "$SEARCH_BENCH_CORPUS" | sha256sum -c -
cp "$root/benchmarks/results/linux/bleve-sequential.txt" "$out/sequential.txt"
run compile go test -run '^$' .
run correctness go test -run '^TestComparisonCorrectness$' -v -count=1 .
run ranking go test -run '^TestWindowsRanking$' -v -count=1 .
run parallel-race go test -race -run '^$' -bench '^BenchmarkWindowsParallel$' -benchtime=100x -cpu=12 -count=1 -timeout=60m .
run parallel go test -run '^$' -bench '^BenchmarkWindowsParallel$' -cpu=1,2,4,8,12 -benchmem -benchtime=2s -count=5 -timeout=60m .
run lifecycle go test -run '^TestWindowsLifecycle$' -v -count=1 -timeout=30m .
run latency go test -run '^TestLinuxLatency$' -v -count=1 -cpu=12 -timeout=30m .
export SEARCH_BENCH_MEMORY_DIR="$out/memory-indexes"
mkdir -p "$SEARCH_BENCH_MEMORY_DIR"
for engine in SearchGO Bleve; do
 export SEARCH_BENCH_ENGINE="$engine"
 run "memory-build-$engine" go test -run '^TestLinuxMemoryBuild$' -v -count=1 .
 for round in 1 2 3; do run "memory-$engine-$round" go test -run '^TestLinuxMemory$' -v -count=1 .; done
done
export SEARCH_BENCH_ENGINE=''
run relevance-scifact go test -run '^TestWindowsRelevance$' -v -count=1 -timeout=30m .
