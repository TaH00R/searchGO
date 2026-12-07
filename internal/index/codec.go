package index

import (
	"encoding/gob"
	"fmt"
	"io"

	"search-engine/internal/document"
)

const indexFormatVersion uint32 = 1

type indexSnapshot struct {
	Version   uint32
	Config    document.Config
	Terms     map[string][]Posting
	Documents []Document
}

func (idx *InvertedIndex) Save(output io.Writer, cfg document.Config) error {
	snapshot := indexSnapshot{
		Version:   indexFormatVersion,
		Config:    cfg,
		Terms:     idx.terms,
		Documents: idx.documents,
	}

	if err := gob.NewEncoder(output).Encode(snapshot); err != nil {
		return fmt.Errorf("encode index: %w", err)
	}

	return nil
}

func Load(input io.Reader) (*InvertedIndex, document.Config, error) {
	var snapshot indexSnapshot

	if err := gob.NewDecoder(input).Decode(&snapshot); err != nil {
		return nil, document.Config{}, fmt.Errorf("decode index: %w", err)
	}

	if snapshot.Version != indexFormatVersion {
		return nil, document.Config{}, fmt.Errorf(
			"unsupported index format version %d, expected %d",
			snapshot.Version,
			indexFormatVersion,
		)
	}

	idx := &InvertedIndex{
		terms:     snapshot.Terms,
		documents: snapshot.Documents,
	}

	if idx.terms == nil {
		idx.terms = make(map[string][]Posting)
	}

	return idx, snapshot.Config, nil
}
