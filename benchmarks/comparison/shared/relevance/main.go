package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"search-engine/internal/document"
	"strings"
)

type row struct {
	ID    string `json:"_id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func read(path string, fn func(row)) {
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 65536), 16*1024*1024)
	for s.Scan() {
		var r row
		check(json.Unmarshal(s.Bytes(), &r))
		fn(r)
	}
	check(s.Err())
}
func main() {
	if len(os.Args) != 3 {
		panic("usage: relevance <scifact> <out>")
	}
	dir, out := os.Args[1], os.Args[2]
	check(os.MkdirAll(out, 0755))
	p := document.NewProcessor(document.DefaultConfig())
	docs, e := os.Create(filepath.Join(out, "scifact.jsonl"))
	check(e)
	ids, e := os.Create(filepath.Join(out, "scifact-ids.tsv"))
	check(e)
	qs, e := os.Create(filepath.Join(out, "scifact-queries.tsv"))
	check(e)
	enc := json.NewEncoder(docs)
	i := 0
	read(filepath.Join(dir, "corpus.jsonl"), func(r row) {
		d, e := p.ProcessDocument(document.Document{Title: r.Title, Content: r.Title + " " + r.Text, Language: "en"})
		check(e)
		check(enc.Encode(struct {
			ID     int      `json:"id"`
			Tokens []string `json:"tokens"`
		}{i, d.Analysis.Tokens}))
		_, e = fmt.Fprintf(ids, "%d\t%s\n", i, r.ID)
		check(e)
		i++
	})
	if i != 5183 {
		panic("unexpected corpus size")
	}
	read(filepath.Join(dir, "queries.jsonl"), func(r row) {
		_, e := fmt.Fprintf(qs, "%s\t%s\n", r.ID, strings.Join(p.AnalyzeQuery(r.Text, "en"), " "))
		check(e)
	})
	check(docs.Close())
	check(ids.Close())
	check(qs.Close())
}
