package sgidx

import (
	"errors"
	"math"

	"search-engine/internal/index"
	postingscodec "search-engine/internal/index/postings"
)

var ErrDocumentID = errors.New("invalid binary document ID")

func encodeBinaryPostings(
	dst []byte,
	terms map[string][]index.Posting,
	entries []binaryTermEntry,
) ([]byte, error) {
	start := len(dst)

	for _, entry := range entries {
		postings, exists := terms[entry.Term]

		if !exists ||
			uint64(len(postings)) != uint64(entry.Count) ||
			uint64(len(dst)-start) != entry.Offset {
			return dst[:start], errBinaryPostingRef
		}

		before := len(dst)

		encoded, err := postingscodec.Encode(dst, postings)
		if err != nil {
			return encoded[:start], err
		}

		dst = encoded

		if uint64(len(dst)-before) != entry.Length {
			return dst[:start], errBinaryPostingRef
		}
	}

	return dst, nil
}

func decodeBinaryPostings(
	src []byte,
	entries []binaryTermEntry,
	postingCount uint64,
	documentCount uint64,
) (map[string][]index.Posting, error) {
	if postingCount > uint64(math.MaxInt)/8 ||
		postingCount > uint64(len(src))/2 {
		return nil, errBinaryTermCount
	}

	terms := make(map[string][]index.Posting, len(entries))
	arena := make([]index.Posting, int(postingCount))

	var position int
	var expectedOffset uint64

	for _, entry := range entries {
		if entry.Count == 0 ||
			uint64(entry.Count) > documentCount ||
			entry.Offset != expectedOffset ||
			entry.Offset > uint64(len(src)) ||
			entry.Length > uint64(len(src))-entry.Offset ||
			uint64(entry.Count) > uint64(len(arena)-position) {
			return nil, errBinaryPostingRef
		}

		if _, exists := terms[entry.Term]; exists {
			return nil, errBinaryTermOrder
		}

		start := int(entry.Offset)
		end := int(entry.Offset + entry.Length)

		count := int(entry.Count)
		next := position + count

		buffer := arena[position:position:next]

		decoded, err := postingscodec.DecodeInto(
			buffer,
			src[start:end],
			count,
		)

		if err != nil {
			return nil, err
		}

		if uint64(decoded[len(decoded)-1].DocID) >= documentCount {
			return nil, ErrDocumentID
		}

		terms[entry.Term] = decoded[:count:count]

		position = next
		expectedOffset += entry.Length
	}

	if position != len(arena) ||
		expectedOffset != uint64(len(src)) {
		return nil, errBinaryPostingRef
	}

	return terms, nil
}
