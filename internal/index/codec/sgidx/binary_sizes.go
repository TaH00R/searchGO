package sgidx

import (
	"math"
	"math/bits"

	"search-engine/internal/index"
	postingscodec "search-engine/internal/index/postings"
)

func uint64EncodedSize(value uint64) int {
	return max(1, (bits.Len64(value)+6)/7)
}

func binaryStringEncodedSize(value string) (uint64, error) {
	length := uint64(len(value))

	if length > math.MaxUint32 {
		return 0, errBinaryStringSize
	}

	return length + uint64(postingscodec.Uint32EncodedSize(uint32(length))), nil
}

func binaryDocumentsEncodedSize(
	documents []index.Document,
) (int, error) {
	var total uint64

	for _, doc := range documents {
		urlSize, err := binaryStringEncodedSize(doc.URL)
		if err != nil {
			return 0, err
		}

		titleSize, err := binaryStringEncodedSize(doc.Title)
		if err != nil {
			return 0, err
		}

		size := urlSize +
			titleSize +
			uint64(postingscodec.Uint32EncodedSize(doc.Length))

		if size > uint64(math.MaxInt)-total {
			return 0, errBinarySize
		}

		total += size
	}

	return int(total), nil
}

func binaryDictionaryEncodedSize(
	entries []binaryTermEntry,
) (int, error) {
	var total uint64
	var previous string

	for _, entry := range entries {
		if entry.Term == "" ||
			uint64(len(entry.Term)) > math.MaxUint32 {
			return 0, errBinaryDictionary
		}

		prefix := sharedPrefixLength(previous, entry.Term)
		suffixLength := len(entry.Term) - prefix

		size := uint64(postingscodec.Uint32EncodedSize(uint32(prefix))) +
			uint64(postingscodec.Uint32EncodedSize(uint32(suffixLength))) +
			uint64(suffixLength) +
			uint64(postingscodec.Uint32EncodedSize(entry.Count)) +
			uint64(uint64EncodedSize(entry.Length))

		if size > uint64(math.MaxInt)-total {
			return 0, errBinarySize
		}

		total += size
		previous = entry.Term
	}

	return int(total), nil
}
