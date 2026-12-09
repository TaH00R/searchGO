package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"search-engine/internal/document"
)

type inputDocument struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Language string `json:"language"`
}

type outputDocument struct {
	ID     int      `json:"id"`
	Tokens []string `json:"tokens"`
}

func main() {
	if len(os.Args) != 3 && len(os.Args) != 4 {
		log.Fatal("usage: exporter <input.jsonl> <output.jsonl> [queries.tsv]")
	}

	input, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer input.Close()

	output, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}

	writer := bufio.NewWriterSize(output, 1024*1024)
	encoder := json.NewEncoder(writer)

	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	processor := document.NewProcessor(document.DefaultConfig())
	var queries []workload
	if len(os.Args) == 4 {
		queries = phaseAQueries(processor)
	}

	seen := make(map[[32]byte]struct{})
	count := 0
	tokens := 0

	for line := 1; scanner.Scan(); line++ {
		var raw inputDocument

		if err := json.Unmarshal(scanner.Bytes(), &raw); err != nil {
			log.Fatal(err)
		}

		processed, err := processor.ProcessDocument(document.Document{
			Title:    raw.Title,
			Content:  raw.Text,
			Language: raw.Language,
		})

		if err != nil {
			log.Fatalf("%s:%d: processing document: %v", os.Args[1], line, err)
		}

		if len(processed.Analysis.Tokens) == 0 {
			continue
		}

		hash := processed.Document.Hash

		if _, exists := seen[hash]; exists {
			continue
		}

		seen[hash] = struct{}{}

		record := outputDocument{
			ID:     count,
			Tokens: processed.Analysis.Tokens,
		}

		if err := encoder.Encode(record); err != nil {
			log.Fatal(err)
		}

		count++
		tokens += len(record.Tokens)
		if queries != nil {
			countMatches(queries, record.Tokens)
		}
	}

	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}

	if err := writer.Flush(); err != nil {
		log.Fatal(err)
	}
	if err := output.Close(); err != nil {
		log.Fatal(err)
	}
	if queries != nil {
		if err := writeQueries(os.Args[3], queries); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Printf("documents: %d\n", count)
	fmt.Printf("tokens: %d\n", tokens)

	if count > 0 {
		fmt.Printf("average document length: %.6f\n",
			float64(tokens)/float64(count))
	}
}
