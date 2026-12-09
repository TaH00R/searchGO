package main

import (
	"fmt"
	"os"
	"strings"

	"search-engine/internal/document"
)

type workload struct {
	terms                   []string
	expectedAND, expectedOR int
	actualAND, actualOR     int
}

func phaseAQueries(processor *document.Processor) []workload {
	var queries []workload
	for _, row := range []struct {
		text    string
		and, or int
	}{
		{"new york", 3109, 9079},
		{"microsoft windows", 595, 2101},
		{"oil prices", 1506, 3057},
		{"world cup", 511, 4347},
		{"computer", 1259, 1259},
		{"the", 48661, 48661},
		{"international technology market", 4, 4585},
		{"government economic policy", 2, 3242},
		{"football championship results", 0, 1573},
		{"zzznomatchzzz", 0, 0},
	} {
		queries = append(queries, workload{
			terms:       processor.AnalyzeQuery(row.text, "en"),
			expectedAND: row.and, expectedOR: row.or,
		})
	}
	return queries
}

func countMatches(queries []workload, tokens []string) {
	present := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		present[token] = true
	}
	for i := range queries {
		q := &queries[i]
		matched := 0
		for _, term := range q.terms {
			if present[term] {
				matched++
			}
		}
		if matched > 0 {
			q.actualOR++
			if matched == len(q.terms) {
				q.actualAND++
			}
		}
	}
}

func writeQueries(path string, queries []workload) error {
	var andRows, orRows strings.Builder
	for _, q := range queries {
		terms := strings.Join(q.terms, " ")
		if q.actualAND != q.expectedAND || q.actualOR != q.expectedOR {
			return fmt.Errorf("%q: corpus AND/OR counts %d/%d, expected %d/%d", terms, q.actualAND, q.actualOR, q.expectedAND, q.expectedOR)
		}
		fmt.Fprintf(&andRows, "and\t%s\t%d\n", terms, q.actualAND)
		fmt.Fprintf(&orRows, "or\t%s\t%d\n", terms, q.actualOR)
	}
	return os.WriteFile(path, []byte(andRows.String()+orRows.String()), 0644)
}
