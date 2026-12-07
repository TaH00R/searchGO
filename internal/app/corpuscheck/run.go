package corpuscheck

import (
	"fmt"
	"io"

	storage "search-engine/internal/corpus"
)

func Run(path string, minimum uint64, output io.Writer) error {
	state, err := storage.InspectDocumentStorage(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Documents: %d\nUnique URLs: %d\nUnique content hashes: %d\nValid bytes: %d\nTrailing bytes: %d\n", state.Documents, len(state.URLs), len(state.Hashes), state.ValidBytes, state.TrailingBytes)
	if state.TrailingBytes != 0 {
		return fmt.Errorf("incomplete trailing record; recover using the crawler before indexing")
	}
	if uint64(len(state.URLs)) != state.Documents {
		return fmt.Errorf("duplicate document URLs")
	}
	if state.Documents < minimum {
		return fmt.Errorf("corpus below minimum: %d/%d", state.Documents, minimum)
	}
	fmt.Fprintln(output, "Corpus validation passed")
	return nil
}
