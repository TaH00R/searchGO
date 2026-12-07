package postings

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func referenceUint32(
	src []byte,
) (uint32, int, error) {
	value, n := binary.Uvarint(src)

	if n < 0 || value > math.MaxUint32 || n > 5 {
		return 0, 0, errVarintOverflow
	}

	if n == 0 {
		if len(src) >= 5 {
			return 0, 0, errVarintOverflow
		}

		return 0, 0, ErrTruncatedVarint
	}

	return uint32(value), n, nil
}

func TestFastUint32Boundaries(t *testing.T) {
	values := []uint32{
		0,
		1,
		126,
		127,
		128,
		129,
		16383,
		16384,
		2097151,
		2097152,
		268435455,
		268435456,
		math.MaxUint32 - 1,
		math.MaxUint32,
	}

	for _, expected := range values {
		data := AppendUint32(nil, expected)

		actual, n, err := DecodeUint32(data)

		if err != nil {
			t.Fatal(err)
		}

		if actual != expected || n != len(data) {
			t.Fatalf(
				"value=%d decoded=%d bytes=%d",
				expected,
				actual,
				n,
			)
		}
	}
}

func TestFastUint32ExhaustiveSmall(t *testing.T) {
	var buffer [5]byte

	for i := uint32(0); i < 1<<16; i++ {
		data := AppendUint32(buffer[:0], i)

		value, n, err := DecodeUint32(data)

		if err != nil || value != i || n != len(data) {
			t.Fatalf("decoding failed for %d", i)
		}
	}
}

func FuzzFastUint32Equivalence(f *testing.F) {
	seeds := [][]byte{
		{},
		{0},
		{127},
		{128},
		{128, 1},
		{0xff, 0xff, 0xff, 0xff, 0x0f},
		{0xff, 0xff, 0xff, 0xff, 0x10},
		{0x80, 0x80, 0x80, 0x80, 0x80},
		{0xff, 0xff, 0xff, 0xff, 0xff, 0},
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		actual, actualN, actualErr := DecodeUint32(data)

		expected, expectedN, expectedErr :=
			referenceUint32(data)

		if actualErr != nil || expectedErr != nil {
			if !errors.Is(actualErr, expectedErr) {
				t.Fatalf(
					"data=%x actual=%v expected=%v",
					data,
					actualErr,
					expectedErr,
				)
			}

			return
		}

		if actual != expected || actualN != expectedN {
			t.Fatalf(
				"data=%x actual=(%d,%d) expected=(%d,%d)",
				data,
				actual,
				actualN,
				expected,
				expectedN,
			)
		}
	})
}
