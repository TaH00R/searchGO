package analysis

import "unicode"

type Tokenizer struct {
	maxTokenLength int
}

func NewTokenizer(cfg Config) *Tokenizer {
	if cfg.MaxTokenLength <= 0 {
		cfg.MaxTokenLength = DefaultConfig().MaxTokenLength
	}

	return &Tokenizer{
		maxTokenLength: cfg.MaxTokenLength,
	}
}

func isTokenStart(r rune) bool {
	if r < 128 {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
	}
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

func isTokenContinuation(r rune) bool {
	return isTokenStart(r) || (r >= 128 && unicode.IsMark(r))
}

func (t *Tokenizer) Tokenize(text string) []string {
	tokens := make([]string, 0)
	appendToken := func(token string) {
		if cap(tokens) == 0 {
			tokens = make([]string, 0, min(max(len(text)/6, 1), 1024))
		}
		tokens = append(tokens, token)
	}

	start := -1
	length := 0

	for i, r := range text {
		if start == -1 {
			if isTokenStart(r) {
				start = i
				length = 1
			}

			continue
		}

		if isTokenContinuation(r) {
			length++
			continue
		}

		if length <= t.maxTokenLength {
			appendToken(text[start:i])
		}

		start = -1
		length = 0
	}

	if start != -1 && length <= t.maxTokenLength {
		appendToken(text[start:])
	}

	return tokens
}
