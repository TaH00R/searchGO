#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../../.." && pwd)
data=$(realpath -m "${DATA_DIR:-$root/data/benchmarks/scalability}")
results=$(realpath -m "${RESULTS_DIR:-$root/benchmarks/results/linux}")
rebuild=false
case "$#:${1:-}" in
    0:) ;;
    1:--rebuild) rebuild=true ;;
    *) echo "usage: bash build-linux.sh [--rebuild]" >&2; exit 2 ;;
esac
cd "$root"
mkdir -p "$results"
out=$(mktemp -d "$results/scalability-build-XXXXXXXX")
echo "Build logs: $out"
exec 9<"$data"
flock -n -x 9 || { echo "Corpus directory is in use" >&2; exit 1; }
work=$(mktemp -d "$data/.build-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
go build -o "$work/indexer" ./cmd/indexer
labels=(60k 100k 250k 500k 1m)
counts=(60000 100000 250000 500000 1000000)
caps_mib=(1280 1792 3328 6144 10240)
for i in "${!labels[@]}"; do
    label=${labels[i]}
    corpus="$data/wikipedia-$label.jsonl"
    index="$data/wikipedia-$label.sgidx"
    if [[ -e $index && $rebuild == false ]]; then
        echo "Keeping $index"
        continue
    fi
    cap=${caps_mib[i]}
    count=${counts[i]}
    [[ $(wc -l < "$corpus") -eq $count ]] || { echo "Wrong line count: $corpus" >&2; exit 1; }
    cp /proc/meminfo "$out/memory-before-$label.txt"
    available=$(awk '$1 == "MemAvailable:" {print $2}' "$out/memory-before-$label.txt")
    if (( available < (cap + 1024) * 1024 )); then
        echo "Need $((cap + 1024)) MiB available to build $label; found $((available / 1024)) MiB" >&2
        exit 1
    fi
    log="$out/build-$label.txt"
    systemd-run --user --scope -p "MemoryMax=${cap}M" -p MemorySwapMax=1G \
        /usr/bin/time -v "$work/indexer" -input "$corpus" -output "$work/index.sgidx" -format sgidx \
        >"$log" 2>&1 || { cat "$log" >&2; exit 1; }
    cp /proc/meminfo "$out/memory-after-$label.txt"
    grep -Fx "Indexed $count of $count documents" "$log"
    if [[ $rebuild == true ]]; then
        mv -fT "$work/index.sgidx" "$index"
    else
        ln "$work/index.sgidx" "$index"
        rm "$work/index.sgidx"
    fi
done
