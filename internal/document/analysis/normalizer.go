package analysis

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Normalizer struct {
	folder cases.Caser
}

func NewNormalizer() *Normalizer {
	return &Normalizer{
		folder: cases.Fold(),
	}
}

func IsASCII(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func (n *Normalizer) Normalize(text string) string {
	if text == "" {
		return ""
	}

	if IsASCII(text) {
		return CleanWhitespace(strings.ToLower(text))
	}

	text = strings.ToValidUTF8(text, " ")
	text = n.folder.String(text)
	text = norm.NFC.String(text)

	return CleanWhitespace(text)
}
