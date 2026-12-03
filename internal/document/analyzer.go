package document

import "strings"

type Analyzer struct {
	normalizer *Normalizer
	tokenizer  *Tokenizer
	stopWords  *StopWordFilter
	stemmer    *Stemmer
}

func NewAnalyzer(cfg Config) *Analyzer {
	return &Analyzer{
		normalizer: NewNormalizer(),
		tokenizer:  NewTokenizer(cfg),
		stopWords:  NewStopWordFilter(cfg),
		stemmer:    NewStemmer(cfg),
	}
}

func isEnglishLanguage(language string) bool {
	language = strings.ToLower(strings.TrimSpace(language))

	return language == "en" ||
		strings.HasPrefix(language, "en-")
}

func (a *Analyzer) analyzeTokens(
	text string,
	language string,
) []string {
	normalized := a.normalizer.Normalize(text)
	tokens := a.tokenizer.Tokenize(normalized)

	if isEnglishLanguage(language) {
		if a.stopWords.Enabled() {
			kept := tokens[:0]
			for _, token := range tokens {
				if !a.stopWords.IsStopWord(token) {
					kept = append(kept, token)
				}
			}
			clear(tokens[len(kept):])
			tokens = kept
		}
		tokens = a.stemmer.StemTokens(tokens)
	}

	return tokens
}

func calculateTermFrequency(tokens []string) map[string]uint32 {
	frequencies := make(map[string]uint32)

	for _, token := range tokens {
		frequencies[token]++
	}

	return frequencies
}

func (a *Analyzer) Analyze(
	text string,
	language string,
) Analysis {
	tokens := a.analyzeTokens(text, language)

	return Analysis{
		Tokens:        tokens,
		TermFrequency: calculateTermFrequency(tokens),
		Length:        uint32(len(tokens)),
	}
}

func (a *Analyzer) AnalyzeDocument(doc Document) Analysis {
	return a.Analyze(doc.Content, doc.Language)
}

func (a *Analyzer) AnalyzeQuery(
	query string,
	language string,
) []string {
	return a.analyzeTokens(query, language)
}
