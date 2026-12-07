package main

import (
	"flag"
	"fmt"
	"os"

	"search-engine/internal/document"
	"search-engine/internal/index"
)

func run(input, output, format string) error {
	storageFormat, err := index.ResolveIndexFormat(
		output,
		format,
	)
	if err != nil {
		return err
	}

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

	if err := idx.SaveFile(
		output,
		cfg,
		storageFormat,
	); err != nil {
		return fmt.Errorf("save index: %w", err)
	}

	info, err := os.Stat(output)
	if err != nil {
		return fmt.Errorf("stat index: %w", err)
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

	fmt.Println("\n========== STORAGE STATISTICS ==========")
	fmt.Printf("Format: %s\n", storageFormat)
	fmt.Printf("File size: %d bytes\n", info.Size())
	fmt.Printf("File size: %.3f MiB\n", float64(info.Size())/1048576)

	if collection.DocumentCount > 0 {
		fmt.Printf(
			"Bytes per document: %.2f\n",
			float64(info.Size())/float64(collection.DocumentCount),
		)
	}

	fmt.Println("========================================")

	return nil
}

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

	if *output == "" {
		storageFormat, err := index.ResolveIndexFormat("", *format)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		*output = "data/index/search." + string(storageFormat)
	}

	if err := run(*input, *output, *format); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
