#!/usr/bin/env bash
set -euo pipefail

suite=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$suite/../../.." && pwd)
data=$(realpath -m "${DATA_DIR:-$root/data/benchmarks/scalability}")
results=$(realpath -m "${RESULTS_DIR:-$root/benchmarks/results/linux}")
queries=$(realpath "${QUERIES:-$suite/queries.txt}")
port=${PORT:-18080}
[[ $port =~ ^[1-9][0-9]{0,4}$ ]] && (( port <= 65535 )) || { echo "Invalid PORT" >&2; exit 2; }
addr="127.0.0.1:$port"
base="http://$addr"
cd "$root"
mkdir -p "$results"
out=$(mktemp -d "$results/scalability-http-XXXXXXXX")
echo "HTTP results: $out"
exec 9<"$data"
flock -n -x 9 || { echo "Corpus directory is in use" >&2; exit 1; }
cp "$queries" "$out/queries.txt"
python3 "$suite/correctness.py" --base-url "$base" --queries "$out/queries.txt" --write-workloads "$out/workloads"
work=$(mktemp -d)
pid=
stop_server() {
    if [[ -n $pid ]]; then
        kill -TERM "$pid" 2>/dev/null || true
        wait "$pid" || true
        pid=
    fi
}
cleanup() {
    stop_server
    rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
go build -o "$work/server" ./cmd/server
go build -o "$work/load" benchmarks/comparison/http/load.go
counts=(60000 100000 250000 500000 1000000)
labels=(60k 100k 250k 500k 1m)
for i in "${!labels[@]}"; do
    label=${labels[i]}
    log="$out/server-$label.txt"
    python3 -c 'import socket, sys
with socket.socket() as sock:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    sock.bind(("127.0.0.1", int(sys.argv[1])))' "$port"
    "$work/server" -index "$data/wikipedia-$label.sgidx" -addr "$addr" -max-concurrent-searches 64 >"$log" 2>&1 &
    pid=$!
    deadline=$((SECONDS + 180))
    until curl -fsS --max-time 2 "$base/ready" 2>/dev/null | python3 -c \
        'import json, sys; sys.exit(json.load(sys.stdin)["status"] != "ready")' 2>/dev/null; do
        if ! kill -0 "$pid" 2>/dev/null || (( SECONDS >= deadline )); then
            cat "$log" >&2
            exit 1
        fi
        sleep 0.25
    done
    kill -0 "$pid"
    curl -fsS --max-time 3 "$base/stats" >"$out/stats-$label.json"
    python3 -c 'import json, sys
with open(sys.argv[1]) as f:
    observed = json.load(f)["documents"]
if observed != int(sys.argv[2]):
    sys.exit(f"Expected {sys.argv[2]} documents, found {observed}")' "$out/stats-$label.json" "${counts[i]}"
    cat "/proc/$pid/smaps_rollup" >"$out/resident-$label.txt"
    for mode in and or; do
        for exact in true false; do
            "$work/load" "$out/workloads/$mode-$exact.json" | tee "$out/http-$label-$mode-$exact.txt"
        done
    done
    cat "/proc/$pid/smaps_rollup" >"$out/resident-after-$label.txt"
    python3 "$suite/correctness.py" --base-url "$base" --queries "$out/queries.txt" \
        2>&1 | tee "$out/correctness-$label.txt"
    stop_server
done
