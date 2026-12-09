import argparse
import hashlib
import json
import os
from contextlib import ExitStack
from pathlib import Path
from tempfile import TemporaryDirectory


SIZES = (60000, 100000, 250000, 500000, 1000000)
REVISION = "b04c8d1ceb2f5cd4588862100d08de323dccfbaa"
DEFAULT_DIR = Path(__file__).resolve().parents[3] / "data/benchmarks/scalability"


def filename(size):
    if size == 1000000:
        label = "1m"
    elif size % 1000 == 0:
        label = f"{size // 1000}k"
    else:
        label = str(size)
    return f"wikipedia-{label}.jsonl"


def export(articles, directory, limit):
    sizes = sorted({size for size in SIZES if size <= limit} | {limit})
    directory.mkdir(parents=True, exist_ok=True)
    for size in sizes:
        if (directory / filename(size)).exists():
            raise FileExistsError(directory / filename(size))
    seen = set()
    with TemporaryDirectory(dir=directory) as tmp:
        with ExitStack() as stack:
            files = {
                size: stack.enter_context((Path(tmp) / filename(size)).open("wb"))
                for size in sizes
            }
            for article in articles:
                text = " ".join(article["text"].split(None, 1000)[:1000])
                if len(text) < 100:
                    continue
                digest = hashlib.sha256(text.encode("utf-8")).digest()
                if digest in seen:
                    continue
                seen.add(digest)
                row = dict(title=article["title"], text=text, language="en", url=article["url"])
                line = (json.dumps(row, ensure_ascii=False) + "\n").encode("utf-8")
                for size, file in files.items():
                    if len(seen) <= size:
                        file.write(line)
                if len(seen) == limit:
                    break
            else:
                raise ValueError(f"stream ended after {len(seen)} unique documents, expected {limit}")
        for size in sizes:
            name = filename(size)
            os.link(Path(tmp) / name, directory / name)


def main():
    parser = argparse.ArgumentParser(description="Stream nested English Wikipedia corpus prefixes.")
    parser.add_argument("--output-dir", type=Path, default=DEFAULT_DIR)
    parser.add_argument("--limit", type=int, default=SIZES[-1])
    args = parser.parse_args()
    if not 1 <= args.limit <= SIZES[-1]:
        parser.error("--limit must be between 1 and 1000000")
    from datasets import load_dataset

    articles = load_dataset("wikimedia/wikipedia", "20231101.en", split="train",
                            revision=REVISION, streaming=True)
    export(articles, args.output_dir, args.limit)


if __name__ == "__main__":
    main()
