package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"search-engine/internal/document"
	"search-engine/internal/index"
)

func run(input, output string) error {
	corpus, err := os.Open(input)
	if err != nil {
		return fmt.Errorf("open corpus: %w", err)
	}
	defer corpus.Close()

	cfg := document.DefaultConfig()
	idx, stats, err := index.Build(corpus, cfg)
	if err != nil {
		return fmt.Errorf("build index: %w", err)
	}

	dir := filepath.Dir(output)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create index directory: %w", err)
	}

	file, err := os.CreateTemp(dir, ".search-*.gob")
	if err != nil {
		return fmt.Errorf("create temporary index: %w", err)
	}
	defer os.Remove(file.Name())

	saveErr := idx.Save(file, cfg)
	closeErr := file.Close()
	if saveErr != nil {
		return saveErr
	}
	if closeErr != nil {
		return fmt.Errorf("close index: %w", closeErr)
	}

	if err := os.Rename(file.Name(), output); err != nil {
		return fmt.Errorf("move index into place: %w", err)
	}

	fmt.Printf("Indexed %d of %d documents\n", stats.Indexed, stats.Read)
	fmt.Printf("Skipped %d duplicates and %d empty documents\n", stats.Duplicates, stats.Empty)
	fmt.Printf("Saved %s\n", output)

	collection := idx.Statistics()

	fmt.Println("\n========== INDEX STATISTICS ==========")
	fmt.Printf("Documents: %d\n", collection.DocumentCount)
	fmt.Printf("Vocabulary: %d\n", collection.VocabularySize)
	fmt.Printf("Total tokens: %d\n", collection.TotalTokens)
	fmt.Printf("Total postings: %d\n", collection.TotalPostings)
	fmt.Printf("Average document length: %.2f\n", collection.AverageDocLength)
	fmt.Println("======================================")

	return nil
}

func main() {
	input := flag.String("input", "data/documents.jsonl", "Path to the JSONL corpus")
	output := flag.String("output", "data/index/search.gob", "Path to the saved index")
	flag.Parse()

	if err := run(*input, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
