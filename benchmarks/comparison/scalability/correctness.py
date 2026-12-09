import argparse
import json
import math
import sys
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import urlopen


DEFAULT_QUERIES = Path(__file__).with_name("queries.txt")
K = 10
PRUNED = {"wand", "maxscore", "blockmax"}


def url(base, query, mode, strategy, exact_count):
    params = dict(q=query, mode=mode, rank="bm25", k=K, strategy=strategy, exact_count=exact_count)
    return base.rstrip("/") + "/search?" + urlencode(params)


def fetch(address):
    with urlopen(address, timeout=10) as response:
        return json.load(response)


def verify_options(base, query):
    auto = fetch(url(base, query, "or", "auto", "true"))
    if auto["plan"]["Strategy"] != "daat" or auto["total_matches_exact"] is not True:
        raise ValueError("auto exact BM25 OR probe did not select exhaustive DAAT")
    for strategy, exact, message in [
        ("invalid", "true", "invalid retrieval strategy"),
        ("auto", "invalid", "invalid exact_count value"),
        ("wand", "true", "pruning strategy requires non-exact counting"),
    ]:
        try:
            fetch(url(base, query, "or", strategy, exact))
        except HTTPError as error:
            if error.code == 400 and json.load(error).get("error") == message:
                continue
            raise
        raise ValueError(f"server accepted strategy={strategy} exact_count={exact}")
    probe = fetch(url(base, query, "or", "wand", "false"))
    if probe["plan"]["Strategy"] != "wand" or probe["total_matches_exact"] is not False:
        raise ValueError("server did not execute the non-exact WAND probe")


def inspect_result(response, query, strategy, exact):
    selected = response["plan"]["Strategy"]
    if response["query"] != query or selected not in PRUNED | {"daat", "reference"}:
        raise ValueError("unexpected query or plan")
    if strategy == "reference" and selected != "reference":
        raise ValueError(f"reference request executed {selected}")
    if strategy == "auto" and response["plan"]["Reason"] == "explicit strategy override":
        raise ValueError("auto request used an explicit override")
    count = response["total_matches"]
    counted = response["total_matches_exact"]
    expected_exact = selected not in PRUNED
    if type(count) is not int or counted is not expected_exact:
        raise ValueError("invalid match count or exactness for the selected plan")
    hits = response["results"]
    if not isinstance(hits, list) or len(hits) > K:
        raise ValueError("invalid result list")
    if counted:
        if count < 0 or len(hits) != min(count, K):
            raise ValueError("exact count disagrees with result length")
    elif exact or count != -1:
        raise ValueError("missing requested exact count or invalid unknown-count sentinel")
    ids, scores = [], []
    for hit in hits:
        doc_id, score = hit["doc_id"], hit["score"]
        if type(doc_id) is not int or not 0 <= doc_id < 2**32 or doc_id in ids:
            raise ValueError(f"invalid or duplicate doc_id {doc_id}")
        if type(score) not in (float, int) or not math.isfinite(score):
            raise ValueError(f"invalid score for doc_id {doc_id}")
        ids.append(doc_id)
        scores.append(score)
    return ids, scores, count


def compare(base, queries):
    verify_options(base, queries[0])
    for query in queries:
        for mode in ("and", "or"):
            try:
                ref = fetch(url(base, query, mode, "reference", "true"))
                ids, scores, count = inspect_result(ref, query, "reference", True)
                for exact in ("true", "false"):
                    auto = fetch(url(base, query, mode, "auto", exact))
                    actual, values, total = inspect_result(auto, query, "auto", exact == "true")
                    if actual != ids:
                        raise ValueError(f"ranked doc_ids {actual} differ from {ids}")
                    for doc_id, a, b in zip(ids, values, scores):
                        if not math.isclose(a, b, rel_tol=1e-9, abs_tol=1e-12):
                            raise ValueError(f"doc_id {doc_id} score {a} differs from {b}")
                    if auto["total_matches_exact"] and total != count:
                        raise ValueError(f"reported count {total} differs from {count}")
            except (KeyError, TypeError, OSError, ValueError) as error:
                raise ValueError(f"{query!r} mode={mode}: {error}") from error


def main():
    parser = argparse.ArgumentParser(description="Compare SearchGO top-k results against exhaustive BM25.")
    parser.add_argument("--base-url", default="http://127.0.0.1:18080")
    parser.add_argument("--queries", type=Path, default=DEFAULT_QUERIES)
    parser.add_argument("--write-workloads", type=Path, metavar="NEW_DIR",
                        help="only generate the four load.go request lists")
    args = parser.parse_args()
    queries = args.queries.read_text(encoding="utf-8").splitlines()
    if len(queries) != 16 or any(not q or q != q.strip() for q in queries):
        parser.error("supply exactly 16 nonempty trimmed query lines")
    if args.write_workloads:
        args.write_workloads.mkdir()
        for mode in ("and", "or"):
            for exact in ("true", "false"):
                rows = [dict(Method="GET", URL=url(args.base_url, q, mode, "auto", exact), Query=q)
                        for q in queries]
                path = args.write_workloads / f"{mode}-{exact}.json"
                path.write_text(json.dumps(rows, indent=2) + "\n", encoding="utf-8")
        return
    compare(args.base_url, queries)
    print(f"Passed {4 * len(queries)} auto/reference comparisons and option checks")


if __name__ == "__main__":
    try:
        main()
    except (KeyError, TypeError, OSError, ValueError) as error:
        sys.exit(f"correctness failed: {error}")
