package document

import (
	"crypto/sha256"
	"errors"
	"strings"
	"sync"

	"search-engine/internal/document/analysis"

	"golang.org/x/text/unicode/norm"
)

var ErrInvalidDocumentID = errors.New("document ID must be nonzero")

func canonicalizeContent(content string) string {
	if analysis.IsASCII(content) {
		return analysis.CleanWhitespace(content)
	}
	content = strings.ToValidUTF8(content, " ")
	content = norm.NFC.String(content)

	return analysis.CleanWhitespace(content)
}

func Fingerprint(content string) [32]byte {
	canonical := canonicalizeContent(content)

	return sha256.Sum256([]byte(canonical))
}

type Deduplicator struct {
	mu   sync.RWMutex
	seen map[[32]byte]uint32
}

func NewDeduplicator() *Deduplicator {
	return &Deduplicator{
		seen: make(map[[32]byte]uint32),
	}
}

func (d *Deduplicator) Register(
	hash [32]byte,
	id uint32,
) (uint32, bool, error) {
	if id == 0 {
		return 0, false, ErrInvalidDocumentID
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if existing, exists := d.seen[hash]; exists {
		return existing, true, nil
	}

	d.seen[hash] = id

	return id, false, nil
}

func (d *Deduplicator) Lookup(
	hash [32]byte,
) (uint32, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	id, exists := d.seen[hash]

	return id, exists
}

func (d *Deduplicator) Size() int {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return len(d.seen)
}
