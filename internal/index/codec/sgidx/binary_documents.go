package sgidx

import (
	"errors"
	"math"

	"search-engine/internal/index"
)

var errBinaryDocumentCount = errors.New("invalid document count")

func encodeBinaryDocuments(
	dst []byte,
	documents []index.Document,
) ([]byte, error) {
	start := len(dst)

	encoder := binaryEncoder{data: dst}

	for _, doc := range documents {
		encoder.writeString(doc.URL)
		encoder.writeString(doc.Title)
		encoder.writeUint32(doc.Length)

		if encoder.err != nil {
			return encoder.data[:start], encoder.err
		}
	}

	return encoder.data, nil
}

func decodeBinaryDocuments(
	src []byte,
	count uint64,
) ([]index.Document, error) {
	if count > uint64(math.MaxInt) ||
		count > uint64(len(src))/3 ||
		count > uint64(math.MaxUint32)+1 {
		return nil, errBinaryDocumentCount
	}

	if count == 0 {
		if len(src) != 0 {
			return nil, errBinaryTrailingData
		}

		return nil, nil
	}

	documents := make([]index.Document, int(count))
	decoder := binaryDecoder{data: src}

	var arena binaryStringArena

	arena.grow(len(src) - int(count)*3)

	for i := range documents {
		documents[i] = index.Document{
			URL:    arena.readString(&decoder),
			Title:  arena.readString(&decoder),
			Length: decoder.readUint32(),
		}

		if decoder.err != nil {
			return nil, decoder.err
		}
	}

	if err := decoder.finish(); err != nil {
		return nil, err
	}

	return documents, nil
}
