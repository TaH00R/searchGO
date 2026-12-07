package main

import (
	"flag"
	"fmt"
	"os"

	indexapp "search-engine/internal/app/index"
)

func main() {
	input := flag.String(
		"input",
		"data/documents.jsonl",
		"Path to the JSONL corpus",
	)

	output := flag.String(
		"output",
		"",
		"Path to the saved index",
	)

	format := flag.String(
		"format",
		"auto",
		"Index storage format: auto, sgidx, gob",
	)

	flag.Parse()

	if err := indexapp.Run(*input, *output, *format); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
