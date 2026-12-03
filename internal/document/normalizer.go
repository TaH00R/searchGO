package document

import (
	"strings"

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

func (n *Normalizer) Normalize(text string) string {
	if text == "" {
		return ""
	}

	text = strings.ToValidUTF8(text, " ")
	text = n.folder.String(text)
	text = norm.NFC.String(text)

	return cleanWhitespace(text)
}
