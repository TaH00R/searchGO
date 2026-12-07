package postings

import (
	"errors"
	"math"
	"testing"
)

func TestUint32Varint(t *testing.T) {
	tests := []struct {
		value uint32
		size  int
	}{
		{0, 1},
		{1, 1},
		{127, 1},
		{128, 2},
		{300, 2},
		{16383, 2},
		{16384, 3},
		{60000, 3},
		{2097151, 3},
		{2097152, 4},
		{268435455, 4},
		{268435456, 5},
		{math.MaxUint32, 5},
	}

	for _, tt := range tests {
		encoded := AppendUint32(nil, tt.value)

		if len(encoded) != tt.size {
			t.Fatalf(
				"value %d: expected %d bytes, got %d",
				tt.value,
				tt.size,
				len(encoded),
			)
		}

		decoded, n, err := DecodeUint32(encoded)

		if err != nil {
			t.Fatal(err)
		}

		if decoded != tt.value || n != tt.size {
			t.Fatalf(
				"round trip failed for %d",
				tt.value,
			)
		}
	}
}

func TestUint32VarintInvalid(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"Empty", nil, ErrTruncatedVarint},
		{"Truncated", []byte{0x80}, ErrTruncatedVarint},
		{
			"Overflow",
			[]byte{0xff, 0xff, 0xff, 0xff, 0x10},
			errVarintOverflow,
		},
		{
			"TooLong",
			[]byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
			errVarintOverflow,
		},
		{
			"Unterminated",
			[]byte{0x80, 0x80, 0x80, 0x80, 0x80},
			errVarintOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := DecodeUint32(tt.data)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func FuzzUint32Varint(f *testing.F) {
	f.Add(uint32(0))
	f.Add(uint32(127))
	f.Add(uint32(128))
	f.Add(uint32(60000))
	f.Add(uint32(math.MaxUint32))

	f.Fuzz(func(t *testing.T, value uint32) {
		encoded := AppendUint32(nil, value)
		decoded, n, err := DecodeUint32(encoded)

		if err != nil {
			t.Fatal(err)
		}

		if decoded != value || n != len(encoded) {
			t.Fatal("round trip mismatch")
		}
	})
}

func FuzzUint32VarintDecode(f *testing.F) {
	f.Add([]byte{0})
	f.Add([]byte{0xac, 0x02})
	f.Add([]byte{0xff, 0xff})

	f.Fuzz(func(t *testing.T, data []byte) {
		value, n, err := DecodeUint32(data)

		if err != nil {
			return
		}

		if n <= 0 || n > 5 || n > len(data) {
			t.Fatal("invalid consumed byte count")
		}

		encoded := AppendUint32(nil, value)
		decoded, consumed, err := DecodeUint32(encoded)

		if err != nil || decoded != value ||
			consumed != len(encoded) {
			t.Fatal("invalid decoded value")
		}
	})
}

func BenchmarkUint32Varint(b *testing.B) {
	values := []uint32{
		0, 1, 3, 7, 15, 127,
		128, 300, 16384, 60000,
		math.MaxUint32,
	}

	b.Run("Encode", func(b *testing.B) {
		dst := make([]byte, 0, 5)
		i := 0

		b.ReportAllocs()

		for b.Loop() {
			dst = AppendUint32(dst[:0], values[i])
			i = (i + 1) % len(values)
		}
	})

	b.Run("Decode", func(b *testing.B) {
		encoded := make([][]byte, len(values))

		for i, value := range values {
			encoded[i] = AppendUint32(nil, value)
		}

		i := 0

		b.ReportAllocs()

		for b.Loop() {
			_, _, err := DecodeUint32(encoded[i])

			if err != nil {
				b.Fatal(err)
			}

			i = (i + 1) % len(encoded)
		}
	})
}
