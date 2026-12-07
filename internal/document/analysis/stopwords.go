package analysis

var defaultEnglishStopWords = [...]string{
	"a", "an", "and", "are", "as", "at",
	"be", "been", "but", "by",
	"can", "could",
	"did", "do", "does",
	"for", "from",
	"had", "has", "have",
	"he", "her", "him", "his", "how",
	"i", "if", "in", "into", "is", "it", "its",
	"me", "my",
	"of", "on", "or", "our", "out",
	"she", "so",
	"than", "that", "the", "their", "them",
	"then", "there", "these", "they", "this", "those",
	"to", "too",
	"up", "us",
	"was", "we", "were", "what", "when", "where",
	"which", "who", "will", "with", "would",
	"you", "your",
}

type StopWordFilter struct {
	enabled bool
	words   map[string]struct{}
}

func NewStopWordFilter(cfg Config) *StopWordFilter {
	return NewCustomStopWordFilter(
		cfg.RemoveStopWords,
		defaultEnglishStopWords[:],
	)
}

func NewCustomStopWordFilter(
	enabled bool,
	words []string,
) *StopWordFilter {
	set := make(map[string]struct{}, len(words))

	normalizer := NewNormalizer()
	tokenizer := NewTokenizer(DefaultConfig())

	for _, word := range words {
		tokens := tokenizer.Tokenize(
			normalizer.Normalize(word),
		)

		if len(tokens) == 1 {
			set[tokens[0]] = struct{}{}
		}
	}

	return &StopWordFilter{
		enabled: enabled,
		words:   set,
	}
}

func (f *StopWordFilter) IsStopWord(token string) bool {
	_, exists := f.words[token]
	return exists
}

func (f *StopWordFilter) Filter(tokens []string) []string {
	if !f.enabled || len(tokens) == 0 {
		return tokens
	}

	first := -1

	for i, token := range tokens {
		if f.IsStopWord(token) {
			first = i
			break
		}
	}

	if first == -1 {
		return tokens
	}

	result := make([]string, 0, len(tokens)-1)

	result = append(result, tokens[:first]...)

	for _, token := range tokens[first+1:] {
		if !f.IsStopWord(token) {
			result = append(result, token)
		}
	}

	return result
}

func (f *StopWordFilter) Enabled() bool {
	return f.enabled
}

func (f *StopWordFilter) Size() int {
	return len(f.words)
}
