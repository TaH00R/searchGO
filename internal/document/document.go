package document

import "search-engine/internal/document/analysis"

type RawDocument struct {
	URL  string
	HTML []byte
}

type Document struct {
	ID          uint32
	URL         string
	Title       string
	Description string
	Headings    []string
	Content     string
	Language    string
	Length      uint32
	Hash        [32]byte
}

type Analysis = analysis.Analysis
type Config = analysis.Config

func DefaultConfig() Config {
	return analysis.DefaultConfig()
}
