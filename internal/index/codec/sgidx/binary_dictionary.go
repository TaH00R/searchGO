package sgidx

import (
	"errors"
	"math"
	"slices"

	"search-engine/internal/index"
	postingscodec "search-engine/internal/index/postings"
)

var (
	errBinaryDictionary = errors.New("invalid binary dictionary")
	errBinaryTermOrder  = errors.New("invalid binary term order")
	errBinaryTermPrefix = errors.New("invalid binary term prefix")
	errBinaryTermCount  = errors.New("invalid binary term count")
	errBinaryPostingRef = errors.New("invalid binary postings reference")
)

type binaryTermEntry struct {
	Term   string
	Count  uint32
	Offset uint64
	Length uint64
}

func sharedPrefixLength(a, b string) int {
	limit := min(len(a), len(b))
	i := 0

	for i < limit && a[i] == b[i] {
		i++
	}

	return i
}

func encodeBinaryDictionary(
	dst []byte,
	entries []binaryTermEntry,
) ([]byte, error) {
	start := len(dst)
	encoder := binaryEncoder{data: dst}

	var previous string
	var offset uint64

	for i, entry := range entries {
		if entry.Term == "" ||
			uint64(len(entry.Term)) > math.MaxUint32 {
			return encoder.data[:start], errBinaryDictionary
		}

		if i > 0 && entry.Term <= previous {
			return encoder.data[:start], errBinaryTermOrder
		}

		if entry.Count == 0 ||
			entry.Offset != offset ||
			entry.Length < uint64(entry.Count)*2 ||
			entry.Length > uint64(entry.Count)*10 ||
			entry.Length > math.MaxUint64-offset {
			return encoder.data[:start], errBinaryPostingRef
		}

		prefix := sharedPrefixLength(previous, entry.Term)

		encoder.writeUint32(uint32(prefix))
		encoder.writeString(entry.Term[prefix:])
		encoder.writeUint32(entry.Count)
		encoder.writeUint64(entry.Length)

		if encoder.err != nil {
			return encoder.data[:start], encoder.err
		}

		previous = entry.Term
		offset += entry.Length
	}

	return encoder.data, nil
}

func decodeBinaryDictionary(
	src []byte,
	termCount uint64,
	postingCount uint64,
	postingsSize uint64,
) ([]binaryTermEntry, error) {
	return decodeBinaryDictionaryLimited(
		src,
		termCount,
		postingCount,
		postingsSize,
		DefaultBinaryLoadLimits(),
	)
}

func decodeBinaryDictionaryLimited(
	src []byte,
	termCount uint64,
	postingCount uint64,
	postingsSize uint64,
	limits BinaryLoadLimits,
) ([]binaryTermEntry, error) {
	if termCount > uint64(math.MaxInt) ||
		termCount > uint64(len(src))/4 ||
		termCount > postingCount {
		return nil, errBinaryTermCount
	}

	if termCount > limits.MaxTerms ||
		postingCount > limits.MaxPostings {
		return nil, errBinaryResourceLimit
	}

	entries := make([]binaryTermEntry, 0, int(termCount))
	decoder := binaryDecoder{data: src}

	var arena binaryStringArena

	initialCapacity := min(
		uint64(len(src)),
		limits.MaxTermBytes,
	)

	arena.grow(int(initialCapacity))

	var previous string
	var offset uint64
	var totalPostings uint64
	var totalTermBytes uint64

	for i := uint64(0); i < termCount; i++ {
		prefix := decoder.readUint32()
		suffixLength := decoder.readUint32()
		suffix := decoder.readBytes(uint64(suffixLength))
		count := decoder.readUint32()
		length := decoder.readUint64()

		if decoder.err != nil {
			return nil, decoder.err
		}

		termLength := uint64(prefix) + uint64(suffixLength)

		if uint64(prefix) > uint64(len(previous)) ||
			termLength > math.MaxUint32 ||
			termLength > uint64(math.MaxInt) {
			return nil, errBinaryTermPrefix
		}

		if termLength == 0 {
			return nil, errBinaryDictionary
		}

		if termLength > limits.MaxTermLength ||
			totalTermBytes > limits.MaxTermBytes ||
			termLength > limits.MaxTermBytes-totalTermBytes ||
			termLength > uint64(math.MaxInt)-totalTermBytes {
			return nil, errBinaryResourceLimit
		}

		if count == 0 ||
			length < uint64(count)*2 ||
			length > uint64(count)*10 ||
			offset > postingsSize ||
			length > postingsSize-offset {
			return nil, errBinaryPostingRef
		}

		if uint64(count) > postingCount-totalPostings {
			return nil, errBinaryTermCount
		}

		term := arena.appendParts(
			previous[:int(prefix)],
			suffix,
		)

		if i > 0 && term <= previous {
			return nil, errBinaryTermOrder
		}

		entries = append(entries, binaryTermEntry{
			Term:   term,
			Count:  count,
			Offset: offset,
			Length: length,
		})

		previous = term
		offset += length
		totalPostings += uint64(count)
		totalTermBytes += termLength
	}

	if err := decoder.finish(); err != nil {
		return nil, err
	}

	if offset != postingsSize {
		return nil, errBinaryPostingRef
	}

	if totalPostings != postingCount {
		return nil, errBinaryTermCount
	}

	return entries, nil
}

func buildBinaryDictionary(
	terms map[string][]index.Posting,
) ([]binaryTermEntry, uint64, uint64, error) {
	keys := make([]string, 0, len(terms))

	for term := range terms {
		if term == "" {
			return nil, 0, 0, errBinaryDictionary
		}

		keys = append(keys, term)
	}

	slices.Sort(keys)

	entries := make([]binaryTermEntry, 0, len(keys))

	var offset uint64
	var totalPostings uint64

	for _, term := range keys {
		postings := terms[term]

		if len(postings) == 0 ||
			uint64(len(postings)) > math.MaxUint32 {
			return nil, 0, 0, errBinaryTermCount
		}

		size, err := postingscodec.EncodedSize(postings)
		if err != nil {
			return nil, 0, 0, err
		}

		count := uint64(len(postings))
		length := uint64(size)

		if length > math.MaxUint64-offset ||
			count > math.MaxUint64-totalPostings {
			return nil, 0, 0, errBinaryPostingRef
		}

		entries = append(entries, binaryTermEntry{
			Term:   term,
			Count:  uint32(count),
			Offset: offset,
			Length: length,
		})

		offset += length
		totalPostings += count
	}

	return entries, totalPostings, offset, nil
}
