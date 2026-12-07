package sgidx

import (
	"fmt"
	"io"
	"math"

	"search-engine/internal/document"
	"search-engine/internal/index"
)

func UnmarshalBinary(
	data []byte,
) (*index.InvertedIndex, document.Config, error) {
	return UnmarshalBinaryWithLimits(
		data,
		DefaultBinaryLoadLimits(),
	)
}

func UnmarshalBinaryWithLimits(
	data []byte,
	limits BinaryLoadLimits,
) (*index.InvertedIndex, document.Config, error) {
	return unmarshalBinaryWithWorkers(
		data,
		limits,
		0,
	)
}

func unmarshalBinaryWithWorkers(
	data []byte,
	limits BinaryLoadLimits,
	workers int,
) (*index.InvertedIndex, document.Config, error) {
	empty := document.Config{}

	header, err := decodeBinaryHeader(data)
	if err != nil {
		return nil, empty, err
	}

	if err := limits.validate(header); err != nil {
		return nil, empty, err
	}

	if header.FileSize != uint64(len(data)) {
		return nil, empty, errBinarySize
	}

	if err := verifyBinaryChecksum(data); err != nil {
		return nil, empty, err
	}

	section := func(s binarySection) []byte {
		start := int(s.Offset)
		end := int(s.Offset + s.Length)

		return data[start:end:end]
	}

	cfg, err := decodeBinaryConfig(
		section(header.Config),
	)
	if err != nil {
		return nil, empty, fmt.Errorf(
			"decode config: %w", err,
		)
	}

	documents, err := decodeBinaryDocuments(
		section(header.Documents),
		header.DocumentCount,
	)
	if err != nil {
		return nil, empty, fmt.Errorf(
			"decode documents: %w", err,
		)
	}

	entries, err := decodeBinaryDictionaryLimited(
		section(header.Dictionary),
		header.TermCount,
		header.PostingCount,
		header.Postings.Length,
		limits,
	)
	if err != nil {
		return nil, empty, fmt.Errorf(
			"decode dictionary: %w", err,
		)
	}

	if workers == 0 {
		workers = automaticBinaryWorkers(
			header.PostingCount,
			len(entries),
		)
	}

	terms, err := decodeBinaryPostingsCompact(
		section(header.Postings),
		entries,
		header.PostingCount,
		header.DocumentCount,
		workers,
	)
	if err != nil {
		return nil, empty, fmt.Errorf(
			"decode postings: %w", err,
		)
	}

	idx := index.Restore(terms, documents)

	return idx, cfg, nil
}

func LoadBinary(
	input io.Reader,
) (*index.InvertedIndex, document.Config, error) {
	return LoadBinaryWithLimits(
		input,
		DefaultBinaryLoadLimits(),
	)
}

func LoadBinaryWithLimits(
	input io.Reader,
	limits BinaryLoadLimits,
) (*index.InvertedIndex, document.Config, error) {
	empty := document.Config{}

	var headerData [binaryHeaderSize]byte

	if _, err := io.ReadFull(input, headerData[:]); err != nil {
		return nil, empty, fmt.Errorf(
			"read SGIDX header: %w", err,
		)
	}

	header, err := decodeBinaryHeader(headerData[:])
	if err != nil {
		return nil, empty, err
	}

	if err := limits.validate(header); err != nil {
		return nil, empty, err
	}

	if header.FileSize > uint64(math.MaxInt) {
		return nil, empty, errBinarySize
	}

	data := make([]byte, int(header.FileSize))
	copy(data, headerData[:])

	if _, err := io.ReadFull(
		input,
		data[binaryHeaderSize:],
	); err != nil {
		return nil, empty, fmt.Errorf(
			"read SGIDX body: %w", err,
		)
	}

	var trailing [1]byte

	n, err := io.ReadFull(input, trailing[:])

	if n != 0 {
		return nil, empty, errBinaryTrailingData
	}

	if err != io.EOF {
		return nil, empty, err
	}

	return UnmarshalBinaryWithLimits(data, limits)
}
