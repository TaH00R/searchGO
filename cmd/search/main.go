package main

import (
	"flag"
	"fmt"
	"os"

	"search-engine/internal/app/search"
)

func main() {
	options := search.DefaultOptions()

	path := flag.String(
		"index",
		"data/index/search.sgidx",
		"Path to the saved SGIDX or GOB index",
	)

	query := flag.String(
		"q",
		"",
		"Search query",
	)

	flag.StringVar(
		&options.Mode,
		"mode",
		options.Mode,
		"Query mode: and, or",
	)

	flag.StringVar(
		&options.Rank,
		"rank",
		options.Rank,
		"Ranking: bm25, tfidf, boolean",
	)

	flag.IntVar(
		&options.Limit,
		"k",
		options.Limit,
		"Maximum returned results",
	)

	language := flag.String(
		"lang",
		"en",
		"Query language",
	)

	flag.Float64Var(
		&options.K1,
		"k1",
		options.K1,
		"BM25 frequency saturation",
	)

	flag.Float64Var(
		&options.B,
		"b",
		options.B,
		"BM25 length normalization",
	)

	flag.StringVar(
		&options.Strategy,
		"strategy",
		options.Strategy,
		"Retrieval: auto, reference, daat, maxscore, wand, blockmax",
	)

	flag.BoolVar(
		&options.RequireExactCount,
		"exact-count",
		options.RequireExactCount,
		"Require exact total match count",
	)

	flag.IntVar(
		&options.BlockSize,
		"block-size",
		options.BlockSize,
		"Postings per score block",
	)

	flag.Parse()

	if err := search.Run(
		*path,
		*query,
		*language,
		options,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
