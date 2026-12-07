package index

import (
	"errors"
	"math"
	"math/bits"
)

var (
	errPostingOrder        = errors.New("invalid posting order")
	errPostingFrequency    = errors.New("invalid posting frequency")
	errPostingCount        = errors.New("invalid posting count")
	errPostingOverflow     = errors.New("posting document ID overflow")
	errPostingTrailingData = errors.New("trailing posting data")
)

func uint32EncodedSize(value uint32) int {
	size := (bits.Len32(value) + 6) / 7

	if size == 0 {
		return 1
	}

	return size
}

func postingsEncodedSize(postings []Posting) (int, error) {
	var previous uint32
	size := 0

	for i, posting := range postings {
		if i > 0 && posting.DocID <= previous {
			return 0, errPostingOrder
		}

		if posting.Frequency == 0 {
			return 0, errPostingFrequency
		}

		gap := posting.DocID - previous

		entrySize := uint32EncodedSize(gap) +
			uint32EncodedSize(posting.Frequency)

		if size > math.MaxInt-entrySize {
			return 0, errPostingCount
		}

		size += entrySize
		previous = posting.DocID
	}

	return size, nil
}

func encodePostings(
	dst []byte,
	postings []Posting,
) ([]byte, error) {
	var previous uint32
	start := len(dst)

	for i, posting := range postings {
		if i > 0 && posting.DocID <= previous {
			return dst[:start], errPostingOrder
		}

		if posting.Frequency == 0 {
			return dst[:start], errPostingFrequency
		}

		gap := posting.DocID - previous

		dst = appendUint32(dst, gap)
		dst = appendUint32(dst, posting.Frequency)

		previous = posting.DocID
	}

	return dst, nil
}

func decodePostings(
	src []byte,
	count int,
) ([]Posting, error) {
	return decodePostingsInto(nil, src, count)
}

func decodePostingsInto(
	dst []Posting,
	src []byte,
	count int,
) ([]Posting, error) {
	start := len(dst)

	if count < 0 ||
		count > len(src)/2 ||
		count > math.MaxInt-start {
		return dst, errPostingCount
	}

	required := start + count

	if cap(dst) < required {
		buffer := make([]Posting, start, required)
		copy(buffer, dst)
		dst = buffer
	}

	dst = dst[:required]

	output := dst[start:]

	var previous uint32

	for i := range output {
		var gap uint32
		var frequency uint32

		if len(src) >= 2 &&
			(src[0]|src[1]) < 0x80 {

			gap = uint32(src[0])
			frequency = uint32(src[1])

			src = src[2:]
		} else {
			value, n, err := decodeUint32(src)
			if err != nil {
				return dst[:start], err
			}

			gap = value
			src = src[n:]

			value, n, err = decodeUint32(src)
			if err != nil {
				return dst[:start], err
			}

			frequency = value
			src = src[n:]
		}

		if i > 0 && gap == 0 {
			return dst[:start], errPostingOrder
		}

		if frequency == 0 {
			return dst[:start], errPostingFrequency
		}

		if gap > math.MaxUint32-previous {
			return dst[:start], errPostingOverflow
		}

		docID := previous + gap

		output[i] = Posting{
			DocID:     docID,
			Frequency: frequency,
		}

		previous = docID
	}

	if len(src) != 0 {
		return dst[:start], errPostingTrailingData
	}

	return dst, nil
}
