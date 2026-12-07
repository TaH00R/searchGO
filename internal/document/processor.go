package document

import (
	"errors"
	"fmt"
	"strings"

	"search-engine/internal/document/analysis"

	"golang.org/x/net/html"
)

var ErrNoIndexableTerms = errors.New("document contains no indexable terms")

type ProcessedDocument struct {
	Document Document
	Analysis Analysis
}

type Processor struct {
	extractor *Extractor
	analyzer  *analysis.Analyzer
}

func NewProcessor(cfg Config) *Processor {
	return &Processor{
		extractor: NewExtractor(cfg),
		analyzer:  analysis.NewAnalyzer(cfg),
	}
}

func (p *Processor) Process(
	raw RawDocument,
) (ProcessedDocument, error) {
	doc, err := p.extractor.Extract(raw)

	if err != nil {
		return ProcessedDocument{}, fmt.Errorf(
			"extract document: %w", err,
		)
	}

	return p.ProcessDocument(doc)
}

func (p *Processor) ProcessDocument(
	doc Document,
) (ProcessedDocument, error) {
	if strings.TrimSpace(doc.Content) == "" {
		return ProcessedDocument{}, ErrEmptyContent
	}

	doc.Hash = Fingerprint(doc.Content)

	analysis := p.analyzer.Analyze(doc.Content, doc.Language)

	if analysis.Length == 0 {
		return ProcessedDocument{}, ErrNoIndexableTerms
	}

	doc.Length = analysis.Length

	return ProcessedDocument{
		Document: doc,
		Analysis: analysis,
	}, nil
}

func (p *Processor) AnalyzeQuery(
	query string,
	language string,
) []string {
	return p.analyzer.AnalyzeQuery(query, language)
}

func (p *Processor) ProcessNode(
	root *html.Node,
	url string,
) (ProcessedDocument, error) {
	doc, err := p.extractor.ExtractNode(root, url)

	if err != nil {
		return ProcessedDocument{}, fmt.Errorf(
			"extract document: %w", err,
		)
	}

	return p.ProcessDocument(doc)
}

func (p *Processor) ProcessNodeMetadata(root *html.Node, url string) (Document, error) {
	doc, err := p.extractor.ExtractNode(root, url)
	if err != nil {
		return Document{}, fmt.Errorf("extract document: %w", err)
	}
	tokens := p.analyzer.AnalyzeQuery(doc.Content, doc.Language)
	if len(tokens) == 0 {
		return Document{}, ErrNoIndexableTerms
	}
	doc.Length = uint32(len(tokens))
	doc.Hash = Fingerprint(doc.Content)
	return doc, nil
}
