package index

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func sampleBinaryHeader() binaryHeader {
	return binaryHeader{
		Version:       binaryFormatVersion,
		DocumentCount: 3,
		TermCount:     2,
		PostingCount:  5,

		Config: binarySection{
			Offset: 128,
			Length: 16,
		},
		Documents: binarySection{
			Offset: 144,
			Length: 64,
		},
		Dictionary: binarySection{
			Offset: 208,
			Length: 32,
		},
		Postings: binarySection{
			Offset: 240,
			Length: 10,
		},

		FooterOffset: 250,
		FileSize:     254,
	}
}

func TestBinaryHeaderRoundTrip(t *testing.T) {
	expected := sampleBinaryHeader()

	encoded, err := encodeBinaryHeader(expected)
	if err != nil {
		t.Fatal(err)
	}

	if len(encoded) != binaryHeaderSize {
		t.Fatal("unexpected header size")
	}

	decoded, err := decodeBinaryHeader(encoded[:])
	if err != nil {
		t.Fatal(err)
	}

	if decoded != expected {
		t.Fatalf("expected %+v, got %+v", expected, decoded)
	}
}

func TestBinaryHeaderEmpty(t *testing.T) {
	h := binaryHeader{
		Version: binaryFormatVersion,

		Config:     binarySection{Offset: 128},
		Documents:  binarySection{Offset: 128},
		Dictionary: binarySection{Offset: 128},
		Postings:   binarySection{Offset: 128},

		FooterOffset: 128,
		FileSize:     132,
	}

	encoded, err := encodeBinaryHeader(h)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeBinaryHeader(encoded[:])
	if err != nil {
		t.Fatal(err)
	}

	if decoded != h {
		t.Fatal("empty header mismatch")
	}
}

func TestBinaryHeaderLayout(t *testing.T) {
	h := sampleBinaryHeader()

	encoded, err := encodeBinaryHeader(h)
	if err != nil {
		t.Fatal(err)
	}

	if string(encoded[:8]) != binaryMagic {
		t.Fatal("magic mismatch")
	}

	fields := []struct {
		offset int
		want   uint64
	}{
		{24, h.DocumentCount},
		{32, h.TermCount},
		{40, h.PostingCount},
		{48, h.Config.Offset},
		{56, h.Config.Length},
		{64, h.Documents.Offset},
		{72, h.Documents.Length},
		{80, h.Dictionary.Offset},
		{88, h.Dictionary.Length},
		{96, h.Postings.Offset},
		{104, h.Postings.Length},
		{112, h.FooterOffset},
		{120, h.FileSize},
	}

	for _, field := range fields {
		got := binary.LittleEndian.Uint64(
			encoded[field.offset : field.offset+8],
		)

		if got != field.want {
			t.Fatalf(
				"offset %d: expected %d, got %d",
				field.offset,
				field.want,
				got,
			)
		}
	}
}

func TestBinaryHeaderInvalid(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
		want   error
	}{
		{
			"Magic",
			func(data []byte) {
				data[0] = 0
			},
			errBinaryMagic,
		},
		{
			"Version",
			func(data []byte) {
				binary.LittleEndian.PutUint32(data[8:12], 2)
			},
			errBinaryVersion,
		},
		{
			"HeaderSize",
			func(data []byte) {
				binary.LittleEndian.PutUint32(data[12:16], 64)
			},
			errBinaryHeader,
		},
		{
			"Flags",
			func(data []byte) {
				binary.LittleEndian.PutUint32(data[16:20], 1)
			},
			errBinaryFlags,
		},
		{
			"Reserved",
			func(data []byte) {
				data[20] = 1
			},
			errBinaryHeader,
		},
		{
			"SectionOverlap",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[64:72], 130)
			},
			errBinarySection,
		},
		{
			"SectionGap",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[64:72], 150)
			},
			errBinarySection,
		},
		{
			"SectionOverflow",
			func(data []byte) {
				binary.LittleEndian.PutUint64(
					data[56:64],
					math.MaxUint64,
				)
			},
			errBinarySection,
		},
		{
			"FooterOffset",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[112:120], 100)
			},
			errBinarySize,
		},
		{
			"FileSize",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[120:128], 1)
			},
			errBinarySize,
		},
		{
			"DocumentCount",
			func(data []byte) {
				binary.LittleEndian.PutUint64(
					data[24:32],
					math.MaxUint64,
				)
			},
			errBinaryCount,
		},
		{
			"TermCount",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[32:40], 100)
			},
			errBinaryCount,
		},
		{
			"PostingCount",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[40:48], 100)
			},
			errBinaryCount,
		},
		{
			"PostingsWithoutDocuments",
			func(data []byte) {
				binary.LittleEndian.PutUint64(data[24:32], 0)
			},
			errBinaryCount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := encodeBinaryHeader(sampleBinaryHeader())
			if err != nil {
				t.Fatal(err)
			}

			tt.mutate(encoded[:])

			_, err = decodeBinaryHeader(encoded[:])

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestBinaryHeaderTruncated(t *testing.T) {
	encoded, err := encodeBinaryHeader(sampleBinaryHeader())
	if err != nil {
		t.Fatal(err)
	}

	for size := 0; size < binaryHeaderSize; size++ {
		_, err := decodeBinaryHeader(encoded[:size])

		if !errors.Is(err, errBinaryHeader) {
			t.Fatalf("size %d: unexpected error %v", size, err)
		}
	}
}

func TestBinaryHeaderInvalidEncode(t *testing.T) {
	h := sampleBinaryHeader()
	h.Version = 0

	_, err := encodeBinaryHeader(h)

	if !errors.Is(err, errBinaryVersion) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func FuzzBinaryHeader(f *testing.F) {
	encoded, err := encodeBinaryHeader(sampleBinaryHeader())
	if err != nil {
		f.Fatal(err)
	}

	f.Add(encoded[:])
	f.Add([]byte{})
	f.Add([]byte(binaryMagic))

	f.Fuzz(func(t *testing.T, data []byte) {
		decoded, err := decodeBinaryHeader(data)
		if err != nil {
			return
		}

		encoded, err := encodeBinaryHeader(decoded)
		if err != nil {
			t.Fatal(err)
		}

		roundTrip, err := decodeBinaryHeader(encoded[:])
		if err != nil {
			t.Fatal(err)
		}

		if decoded != roundTrip {
			t.Fatal("header round trip mismatch")
		}
	})
}

func BenchmarkBinaryHeader(b *testing.B) {
	h := sampleBinaryHeader()

	encoded, err := encodeBinaryHeader(h)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("Encode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(binaryHeaderSize)

		for b.Loop() {
			_, err := encodeBinaryHeader(h)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Decode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(binaryHeaderSize)

		for b.Loop() {
			_, err := decodeBinaryHeader(encoded[:])
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
