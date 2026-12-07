package main

import (
	"flag"
	"fmt"
	"os"

	corpuscheckapp "search-engine/internal/app/corpuscheck"
)

func main() {
	path := flag.String("input", "data/documents.jsonl", "JSONL corpus path")
	minimum := flag.Uint64("min", 10000, "Minimum number of unique documents")
	flag.Parse()
	if err := corpuscheckapp.Run(*path, *minimum, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
