package gob

import (
	stdgob "encoding/gob"
	"fmt"
	"io"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/internal/snapshot"
)

const indexFormatVersion uint32 = 1

type indexSnapshot struct {
	Version   uint32
	Config    document.Config
	Terms     map[string][]index.Posting
	Documents []index.Document
}

func Save(idx *index.InvertedIndex, output io.Writer, cfg document.Config) error {
	terms, documents := idx.CodecData(snapshot.Access{})
	snapshot := indexSnapshot{
		Version:   indexFormatVersion,
		Config:    cfg,
		Terms:     terms,
		Documents: documents,
	}

	if err := stdgob.NewEncoder(output).Encode(snapshot); err != nil {
		return fmt.Errorf("encode index: %w", err)
	}

	return nil
}

func Load(input io.Reader) (*index.InvertedIndex, document.Config, error) {
	var snapshot indexSnapshot

	if err := stdgob.NewDecoder(input).Decode(&snapshot); err != nil {
		return nil, document.Config{}, fmt.Errorf("decode index: %w", err)
	}

	if snapshot.Version != indexFormatVersion {
		return nil, document.Config{}, fmt.Errorf(
			"unsupported index format version %d, expected %d",
			snapshot.Version,
			indexFormatVersion,
		)
	}

	return index.Restore(snapshot.Terms, snapshot.Documents), snapshot.Config, nil
}
