package document

import (
	"errors"
	"fmt"
)

var ErrNoIndexableTerms = errors.New("document contains no indexable terms")

type ProcessedDocument struct {
	Document Document
	Analysis Analysis
}

type Processor struct {
	extractor *Extractor
	analyzer  *Analyzer
}

func NewProcessor(cfg Config) *Processor {
	return &Processor{
		extractor: NewExtractor(cfg),
		analyzer:  NewAnalyzer(cfg),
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
	if cleanWhitespace(doc.Content) == "" {
		return ProcessedDocument{}, ErrEmptyContent
	}

	doc.Hash = Fingerprint(doc.Content)

	analysis := p.analyzer.AnalyzeDocument(doc)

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
