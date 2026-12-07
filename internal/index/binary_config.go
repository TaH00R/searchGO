package index

import (
	"errors"
	"math"

	"search-engine/internal/document"
)

var errBinaryConfig = errors.New("invalid binary configuration")

func encodeBinaryConfig(
	dst []byte,
	cfg document.Config,
) ([]byte, error) {
	if cfg.MaxTokenLength < 0 || cfg.MaxDocumentSize < 0 {
		return dst, errBinaryConfig
	}

	encoder := binaryEncoder{data: dst}

	encoder.writeBool(cfg.RemoveStopWords)
	encoder.writeBool(cfg.EnableStemming)
	encoder.writeUint64(uint64(cfg.MaxTokenLength))
	encoder.writeUint64(uint64(cfg.MaxDocumentSize))

	return encoder.data, encoder.err
}

func decodeBinaryConfig(
	src []byte,
) (document.Config, error) {
	decoder := binaryDecoder{data: src}

	removeStopWords := decoder.readBool()
	enableStemming := decoder.readBool()
	maxTokenLength := decoder.readUint64()
	maxDocumentSize := decoder.readUint64()

	if err := decoder.finish(); err != nil {
		return document.Config{}, err
	}

	if maxTokenLength > uint64(math.MaxInt) ||
		maxDocumentSize > uint64(math.MaxInt) {
		return document.Config{}, errBinaryConfig
	}

	return document.Config{
		RemoveStopWords: removeStopWords,
		EnableStemming:  enableStemming,
		MaxTokenLength:  int(maxTokenLength),
		MaxDocumentSize: int(maxDocumentSize),
	}, nil
}
