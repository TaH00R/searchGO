package sgidx

import (
	"fmt"
	"io"
	"math"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/internal/snapshot"
)

func MarshalBinary(
	idx *index.InvertedIndex,
	cfg document.Config,
) ([]byte, error) {
	terms, documents := idx.CodecData(snapshot.Access{})
	var configBuffer [22]byte

	configData, err := encodeBinaryConfig(
		configBuffer[:0],
		cfg,
	)
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}

	documentSize, err := binaryDocumentsEncodedSize(
		documents,
	)
	if err != nil {
		return nil, fmt.Errorf("size documents: %w", err)
	}

	entries, postingCount, postingsSize, err :=
		buildBinaryDictionary(terms)

	if err != nil {
		return nil, fmt.Errorf("build dictionary: %w", err)
	}

	documentCount := uint64(idx.DocumentCount())

	for _, entry := range entries {
		postings := terms[entry.Term]

		if uint64(len(postings)) > documentCount ||
			uint64(postings[len(postings)-1].DocID) >= documentCount {
			return nil, ErrDocumentID
		}
	}

	dictionarySize, err := binaryDictionaryEncodedSize(entries)
	if err != nil {
		return nil, fmt.Errorf("size dictionary: %w", err)
	}

	offset := uint64(binaryHeaderSize)

	nextSection := func(size uint64) (binarySection, error) {
		if size > math.MaxUint64-offset {
			return binarySection{}, errBinarySize
		}

		section := binarySection{
			Offset: offset,
			Length: size,
		}

		offset += size

		return section, nil
	}

	configSection, err := nextSection(uint64(len(configData)))
	if err != nil {
		return nil, err
	}

	documentSection, err := nextSection(uint64(documentSize))
	if err != nil {
		return nil, err
	}

	dictionarySection, err := nextSection(uint64(dictionarySize))
	if err != nil {
		return nil, err
	}

	postingsSection, err := nextSection(postingsSize)
	if err != nil {
		return nil, err
	}

	if offset > uint64(math.MaxInt)-binaryFooterSize {
		return nil, errBinarySize
	}

	header := binaryHeader{
		Version:       binaryFormatVersion,
		DocumentCount: documentCount,
		TermCount:     uint64(len(entries)),
		PostingCount:  postingCount,

		Config:     configSection,
		Documents:  documentSection,
		Dictionary: dictionarySection,
		Postings:   postingsSection,

		FooterOffset: offset,
		FileSize:     offset + binaryFooterSize,
	}

	encodedHeader, err := encodeBinaryHeader(header)
	if err != nil {
		return nil, fmt.Errorf("encode header: %w", err)
	}

	data := make([]byte, 0, int(header.FileSize))

	data = append(data, encodedHeader[:]...)
	data = append(data, configData...)

	data, err = encodeBinaryDocuments(
		data,
		documents,
	)
	if err != nil {
		return nil, fmt.Errorf("encode documents: %w", err)
	}

	if uint64(len(data)) != header.Dictionary.Offset {
		return nil, errBinarySize
	}

	data, err = encodeBinaryDictionary(
		data,
		entries,
	)
	if err != nil {
		return nil, fmt.Errorf("encode dictionary: %w", err)
	}

	if uint64(len(data)) != header.Postings.Offset {
		return nil, errBinarySize
	}

	data, err = encodeBinaryPostings(
		data,
		terms,
		entries,
	)
	if err != nil {
		return nil, fmt.Errorf("encode postings: %w", err)
	}

	if uint64(len(data)) != header.FooterOffset {
		return nil, errBinarySize
	}

	data = appendBinaryChecksum(data)

	if uint64(len(data)) != header.FileSize {
		return nil, errBinarySize
	}

	return data, nil
}

func SaveBinary(
	idx *index.InvertedIndex,
	output io.Writer,
	cfg document.Config,
) error {
	data, err := MarshalBinary(idx, cfg)
	if err != nil {
		return err
	}

	n, err := output.Write(data)
	if err != nil {
		return fmt.Errorf("write SGIDX: %w", err)
	}

	if n != len(data) {
		return io.ErrShortWrite
	}

	return nil
}
