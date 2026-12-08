package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MinSuggestionPrefix = 2
	MaxSuggestions      = 10
)

type Suggestion struct {
	Query             string `json:"query"`
	Term              string `json:"term"`
	DocumentFrequency int    `json:"document_frequency"`
}

func (e *Engine) Suggest(
	rawQuery string,
	limit int,
) []Suggestion {
	result := make([]Suggestion, 0)

	if limit <= 0 {
		return result
	}

	limit = min(limit, MaxSuggestions)

	if rawQuery == "" {
		return result
	}

	lastRune, _ := utf8.DecodeLastRuneInString(rawQuery)

	if !unicode.IsLetter(lastRune) &&
		!unicode.IsDigit(lastRune) {
		return result
	}

	start := len(rawQuery)

	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(
			rawQuery[:start],
		)

		if !unicode.IsLetter(r) &&
			!unicode.IsDigit(r) {
			break
		}

		start -= size
	}

	prefix := strings.ToLower(rawQuery[start:])

	if utf8.RuneCountInString(prefix) < MinSuggestionPrefix {
		return result
	}

	completions := e.vocabulary.RankedPrefix(
		prefix,
		limit,
	)

	result = make([]Suggestion, 0, len(completions))

	for _, completion := range completions {
		if completion.DocumentFrequency < 2 {
			continue
		}
		result = append(result, Suggestion{
			Query:             rawQuery[:start] + completion.Term,
			Term:              completion.Term,
			DocumentFrequency: completion.DocumentFrequency,
		})
	}

	return result
}
