package postings

import (
	"encoding/binary"
	"errors"
)

var (
	ErrTruncatedVarint = errors.New("truncated varint")
	errVarintOverflow  = errors.New("varint overflows uint32")
)

func AppendUint32(dst []byte, value uint32) []byte {
	return binary.AppendUvarint(dst, uint64(value))
}

func DecodeUint32(src []byte) (uint32, int, error) {
	if len(src) == 0 {
		return 0, 0, ErrTruncatedVarint
	}

	b0 := src[0]

	if b0 < 0x80 {
		return uint32(b0), 1, nil
	}

	if len(src) < 2 {
		return 0, 0, ErrTruncatedVarint
	}

	b1 := src[1]

	value := uint32(b0 & 0x7f)
	value |= uint32(b1&0x7f) << 7

	if b1 < 0x80 {
		return value, 2, nil
	}

	if len(src) < 3 {
		return 0, 0, ErrTruncatedVarint
	}

	b2 := src[2]

	value |= uint32(b2&0x7f) << 14

	if b2 < 0x80 {
		return value, 3, nil
	}

	if len(src) < 4 {
		return 0, 0, ErrTruncatedVarint
	}

	b3 := src[3]

	value |= uint32(b3&0x7f) << 21

	if b3 < 0x80 {
		return value, 4, nil
	}

	if len(src) < 5 {
		return 0, 0, ErrTruncatedVarint
	}

	b4 := src[4]

	if b4 > 0x0f {
		return 0, 0, errVarintOverflow
	}

	value |= uint32(b4) << 28

	return value, 5, nil
}
