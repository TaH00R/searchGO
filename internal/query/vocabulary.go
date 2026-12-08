package query

import (
	"sort"
	"strings"

	"search-engine/internal/index"
)

type Vocabulary struct {
	terms       []string
	frequencies []int
}

type Completion struct {
	Term              string
	DocumentFrequency int
}

func NewVocabulary(idx *index.InvertedIndex) *Vocabulary {
	terms := make([]string, 0, idx.VocabularySize())

	for term := range idx.Terms() {
		terms = append(terms, term)
	}

	sort.Strings(terms)

	frequencies := make([]int, len(terms))

	for i, term := range terms {
		frequencies[i] = idx.Postings(term).Len()
	}

	return &Vocabulary{
		terms:       terms,
		frequencies: frequencies,
	}
}

func (v *Vocabulary) Size() int {
	return len(v.terms)
}

func (v *Vocabulary) Contains(term string) bool {
	i := sort.SearchStrings(v.terms, term)

	return i < len(v.terms) && v.terms[i] == term
}

func (v *Vocabulary) Frequency(term string) int {
	i := sort.SearchStrings(v.terms, term)

	if i >= len(v.terms) || v.terms[i] != term {
		return 0
	}

	return v.frequencies[i]
}

func (v *Vocabulary) Prefix(prefix string, limit int) []string {
	if prefix == "" || limit <= 0 {
		return nil
	}

	start := sort.SearchStrings(v.terms, prefix)
	end := start

	for end < len(v.terms) && end-start < limit {
		if !strings.HasPrefix(v.terms[end], prefix) {
			break
		}

		end++
	}

	if start == end {
		return nil
	}

	matches := make([]string, end-start)
	copy(matches, v.terms[start:end])

	return matches
}

func (v *Vocabulary) RankedPrefix(
	prefix string,
	limit int,
) []Completion {
	if prefix == "" || limit <= 0 {
		return nil
	}

	start := sort.SearchStrings(v.terms, prefix)

	candidates := make([]Completion, 0, min(limit, 8))

	for i := start; i < len(v.terms); i++ {
		if !strings.HasPrefix(v.terms[i], prefix) {
			break
		}

		candidate := Completion{
			Term:              v.terms[i],
			DocumentFrequency: v.frequencies[i],
		}

		pos := sort.Search(len(candidates), func(j int) bool {
			if candidates[j].DocumentFrequency ==
				candidate.DocumentFrequency {
				return candidates[j].Term >= candidate.Term
			}

			return candidates[j].DocumentFrequency <
				candidate.DocumentFrequency
		})

		if pos >= limit {
			continue
		}

		if len(candidates) < limit {
			candidates = append(candidates, Completion{})
		}

		copy(candidates[pos+1:], candidates[pos:])
		candidates[pos] = candidate
	}

	if len(candidates) == 0 {
		return nil
	}

	return candidates
}

func (v *Vocabulary) RelevantPrefix(
	prefix string,
	limit int,
) []string {
	candidates := v.RankedPrefix(prefix, limit)

	if len(candidates) == 0 {
		return nil
	}

	highest := candidates[0].DocumentFrequency
	minimum := highest / 10

	if highest%10 != 0 {
		minimum++
	}

	terms := make([]string, 0, len(candidates))

	for _, candidate := range candidates {
		if candidate.DocumentFrequency < minimum {
			break
		}

		terms = append(terms, candidate.Term)
	}

	return terms
}
