package query

import "unicode/utf8"

const (
	MinPrefixLength  = 3
	MaxExpansions    = 8
	MaxExpandedTerms = 64
)

type Expansion struct {
	Groups   [][]string
	Terms    []string
	Expanded bool
}

func (v *Vocabulary) Expand(terms []string) Expansion {
	result := Expansion{
		Groups: make([][]string, 0, len(terms)),
		Terms:  make([]string, 0, len(terms)),
	}

	seen := make(map[string]struct{}, len(terms))
	budget := MaxExpandedTerms

	for _, term := range terms {
		if term == "" {
			continue
		}

		if _, exists := seen[term]; exists {
			continue
		}

		seen[term] = struct{}{}

		group := []string{term}

		if !v.Contains(term) &&
			utf8.RuneCountInString(term) >= MinPrefixLength &&
			budget > 0 {

			matches := v.RelevantPrefix(
				term,
				min(MaxExpansions, budget),
			)

			if len(matches) > 0 {
				group = matches
				result.Expanded = true
				budget -= len(matches)
			}
		}

		result.Groups = append(result.Groups, group)
		result.Terms = append(result.Terms, group...)
	}

	return result
}
