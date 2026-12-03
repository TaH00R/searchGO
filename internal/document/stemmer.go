package document

import "github.com/kljensen/snowball/english"

type Stemmer struct {
	enabled bool
}

func NewStemmer(cfg Config) *Stemmer {
	return &Stemmer{
		enabled: cfg.EnableStemming,
	}
}

func isStemEligible(token string) bool {
	if len(token) <= 2 {
		return false
	}

	for i := 0; i < len(token); i++ {
		if token[i] < 'a' || token[i] > 'z' {
			return false
		}
	}

	return true
}

func (s *Stemmer) Stem(token string) string {
	if !s.enabled || !isStemEligible(token) {
		return token
	}

	return english.Stem(token, true)
}

func (s *Stemmer) StemTokens(tokens []string) []string {
	if !s.enabled || len(tokens) == 0 {
		return tokens
	}

	var result []string
	var cache map[string]string
	if len(tokens) >= 32 {
		cache = make(map[string]string)
	}

	for i, token := range tokens {
		stemmed := token
		if isStemEligible(token) {
			if cached, ok := cache[token]; ok {
				stemmed = cached
			} else {
				stemmed = english.Stem(token, true)
				if cache != nil && len(cache) < 256 {
					cache[token] = stemmed
				}
			}
		}

		if result == nil {
			if stemmed == token {
				continue
			}

			result = make([]string, len(tokens))
			copy(result, tokens[:i])
		}

		result[i] = stemmed
	}

	if result == nil {
		return tokens
	}

	return result
}

func (s *Stemmer) Enabled() bool {
	return s.enabled
}
