#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
shared=data/benchmarks/shared
mkdir -p "$shared"
work=$(mktemp -d "$shared/.prepare-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
go run ./benchmarks/comparison/shared/exporter data/ag-news.jsonl "$work/ag-news-tokens.jsonl" "$work/queries.tsv"
(
    cd "$work"
    sha256sum -c <<'SUMS'
7c6ea15d65e2bb967b464ab44929462d21751d7929c386cbdc533a5638bf97d9  ag-news-tokens.jsonl
a14020f3c14167637fbac181d8ca3b09409c2712b219bc71bc400d04be00b8f1  queries.tsv
SUMS
)
mv "$work/ag-news-tokens.jsonl" "$work/queries.tsv" "$shared/"
