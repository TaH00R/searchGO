package analysis

type Analysis struct {
	Tokens        []string
	TermFrequency map[string]uint32
	Length        uint32
}

type Config struct {
	RemoveStopWords bool
	EnableStemming  bool
	MaxTokenLength  int
	MaxDocumentSize int
}

func DefaultConfig() Config {
	return Config{
		RemoveStopWords: false,
		EnableStemming:  false,
		MaxTokenLength:  128,
		MaxDocumentSize: 4 * 1024 * 1024,
	}
}
