package analysis

import (
	"strings"
	"unicode"
)

func CleanWhitespace(text string) string {
	if hasCanonicalWhitespace(text) {
		return text
	}
	var b strings.Builder
	start := -1
	for i, r := range text {
		if unicode.IsSpace(r) {
			if start >= 0 {
				if b.Len() > 0 {
					b.WriteByte(' ')
				} else {
					b.Grow(len(text))
				}
				b.WriteString(text[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		if b.Len() == 0 {
			return text[start:]
		}
		b.WriteByte(' ')
		b.WriteString(text[start:])
	}
	return b.String()
}

func hasCanonicalWhitespace(text string) bool {
	previousSpace := true
	for _, r := range text {
		if r == ' ' {
			if previousSpace {
				return false
			}
			previousSpace = true
		} else {
			if r < 128 {
				if r >= '\t' && r <= '\r' {
					return false
				}
			} else if unicode.IsSpace(r) {
				return false
			}
			previousSpace = false
		}
	}
	return text == "" || !previousSpace
}
