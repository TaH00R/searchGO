package sgidx

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/postings"
)

func TestBinaryPrimitivesRoundTrip(t *testing.T) {
	encoder := binaryEncoder{}

	encoder.writeByte(255)
	encoder.writeBool(true)
	encoder.writeBool(false)
	encoder.writeUint32(math.MaxUint32)
	encoder.writeUint64(math.MaxUint64)
	encoder.writeString("SearchGO")
	encoder.writeString("こんにちは")
	encoder.writeString("")
	encoder.writeBytes([]byte{1, 2, 3})

	if encoder.err != nil {
		t.Fatal(encoder.err)
	}

	decoder := binaryDecoder{data: encoder.data}

	if decoder.readByte() != 255 {
		t.Fatal("byte mismatch")
	}

	if !decoder.readBool() {
		t.Fatal("true mismatch")
	}

	if decoder.readBool() {
		t.Fatal("false mismatch")
	}

	if decoder.readUint32() != math.MaxUint32 {
		t.Fatal("uint32 mismatch")
	}

	if decoder.readUint64() != math.MaxUint64 {
		t.Fatal("uint64 mismatch")
	}

	if decoder.readString() != "SearchGO" {
		t.Fatal("string mismatch")
	}

	if decoder.readString() != "こんにちは" {
		t.Fatal("unicode mismatch")
	}

	if decoder.readString() != "" {
		t.Fatal("empty string mismatch")
	}

	if !bytes.Equal(decoder.readBytes(3), []byte{1, 2, 3}) {
		t.Fatal("bytes mismatch")
	}

	if err := decoder.finish(); err != nil {
		t.Fatal(err)
	}
}

func TestBinaryPrimitivesInvalid(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		read func(*binaryDecoder)
		want error
	}{
		{
			"EmptyByte",
			nil,
			func(d *binaryDecoder) { d.readByte() },
			errBinaryTruncated,
		},
		{
			"InvalidBoolean",
			[]byte{2},
			func(d *binaryDecoder) { d.readBool() },
			errBinaryBoolean,
		},
		{
			"TruncatedString",
			[]byte{5, 'a'},
			func(d *binaryDecoder) { d.readString() },
			errBinaryTruncated,
		},
		{
			"TruncatedUint32",
			[]byte{0x80},
			func(d *binaryDecoder) { d.readUint32() },
			postings.ErrTruncatedVarint,
		},
		{
			"TruncatedUint64",
			[]byte{0x80},
			func(d *binaryDecoder) { d.readUint64() },
			errBinaryTruncated,
		},
		{
			"OverflowUint64",
			bytes.Repeat([]byte{0xff}, 10),
			func(d *binaryDecoder) { d.readUint64() },
			errBinaryInteger,
		},
		{
			"TrailingData",
			[]byte{1, 2},
			func(d *binaryDecoder) { d.readByte() },
			errBinaryTrailingData,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoder := binaryDecoder{data: tt.data}

			tt.read(&decoder)

			if err := decoder.finish(); !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestBinaryPrimitivesStickyError(t *testing.T) {
	decoder := binaryDecoder{
		data: []byte{2, 1, 2, 3},
	}

	decoder.readBool()

	remaining := len(decoder.data)

	decoder.readByte()
	decoder.readUint32()
	decoder.readUint64()
	decoder.readString()
	decoder.readBytes(1)

	if len(decoder.data) != remaining {
		t.Fatal("decoder consumed data after failure")
	}

	if !errors.Is(decoder.finish(), errBinaryBoolean) {
		t.Fatal("original error was lost")
	}
}

func TestBinaryConfigRoundTrip(t *testing.T) {
	configs := []document.Config{
		{},
		document.DefaultConfig(),
		{
			RemoveStopWords: true,
			EnableStemming:  true,
			MaxTokenLength:  256,
			MaxDocumentSize: 16 * 1024 * 1024,
		},
		{
			MaxTokenLength:  math.MaxInt,
			MaxDocumentSize: math.MaxInt,
		},
	}

	for _, cfg := range configs {
		encoded, err := encodeBinaryConfig(nil, cfg)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryConfig(encoded)
		if err != nil {
			t.Fatal(err)
		}

		if decoded != cfg {
			t.Fatalf("expected %+v, got %+v", cfg, decoded)
		}
	}
}

func TestBinaryConfigKnownEncoding(t *testing.T) {
	encoded, err := encodeBinaryConfig(
		nil,
		document.DefaultConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := []byte{
		0, 0,
		0x80, 0x01,
		0x80, 0x80, 0x80, 0x02,
	}

	if !bytes.Equal(encoded, expected) {
		t.Fatalf("expected %x, got %x", expected, encoded)
	}
}

func TestBinaryConfigInvalid(t *testing.T) {
	_, err := encodeBinaryConfig(nil, document.Config{
		MaxTokenLength: -1,
	})

	if !errors.Is(err, errBinaryConfig) {
		t.Fatal(err)
	}

	encoder := binaryEncoder{}
	encoder.writeBool(false)
	encoder.writeBool(false)
	encoder.writeUint64(math.MaxUint64)
	encoder.writeUint64(0)

	_, err = decodeBinaryConfig(encoder.data)

	if !errors.Is(err, errBinaryConfig) {
		t.Fatal(err)
	}

	_, err = decodeBinaryConfig([]byte{2, 0, 0, 0})

	if !errors.Is(err, errBinaryBoolean) {
		t.Fatal(err)
	}

	_, err = decodeBinaryConfig([]byte{0, 0, 0, 0, 1})

	if !errors.Is(err, errBinaryTrailingData) {
		t.Fatal(err)
	}
}

func TestBinaryDocumentsRoundTrip(t *testing.T) {
	tests := [][]index.Document{
		nil,
		{},
		{
			{},
		},
		{
			{
				URL:    "https://example.com/go",
				Title:  "Introduction to Go",
				Length: 450,
			},
			{
				URL:    "https://example.com/rust",
				Title:  "Rust Ownership",
				Length: 620,
			},
			{
				URL:    "https://example.com/unicode",
				Title:  "日本語",
				Length: math.MaxUint32,
			},
		},
	}

	for _, docs := range tests {
		encoded, err := encodeBinaryDocuments(nil, docs)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryDocuments(
			encoded,
			uint64(len(docs)),
		)

		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(decoded, docs) {
			t.Fatalf("expected %+v, got %+v", docs, decoded)
		}
	}
}

func TestBinaryDocumentsKnownEncoding(t *testing.T) {
	docs := []index.Document{
		{
			URL:    "a",
			Title:  "b",
			Length: 300,
		},
	}

	encoded, err := encodeBinaryDocuments(nil, docs)
	if err != nil {
		t.Fatal(err)
	}

	expected := []byte{
		1, 'a',
		1, 'b',
		0xac, 0x02,
	}

	if !bytes.Equal(encoded, expected) {
		t.Fatalf("expected %x, got %x", expected, encoded)
	}
}

func TestBinaryDocumentsInvalid(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		count uint64
		want  error
	}{
		{
			"ExcessiveCount",
			[]byte{0, 0, 0},
			math.MaxUint64,
			errBinaryDocumentCount,
		},
		{
			"MissingDocuments",
			nil,
			1,
			errBinaryDocumentCount,
		},
		{
			"TruncatedURL",
			[]byte{10, 'a', 'b'},
			1,
			errBinaryTruncated,
		},
		{
			"TrailingData",
			[]byte{0, 0, 0, 1},
			1,
			errBinaryTrailingData,
		},
		{
			"ZeroCountWithData",
			[]byte{1},
			0,
			errBinaryTrailingData,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeBinaryDocuments(tt.data, tt.count)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestBinaryDocumentsAppend(t *testing.T) {
	prefix := []byte{0xaa, 0xbb}

	docs := []index.Document{
		{
			URL:    "example.com",
			Title:  "Example",
			Length: 100,
		},
	}

	encoded, err := encodeBinaryDocuments(
		slices.Clone(prefix),
		docs,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded[:len(prefix)], prefix) {
		t.Fatal("prefix changed")
	}

	decoded, err := decodeBinaryDocuments(
		encoded[len(prefix):],
		1,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(decoded, docs) {
		t.Fatal("document mismatch")
	}
}

func FuzzBinaryConfig(f *testing.F) {
	encoded, err := encodeBinaryConfig(
		nil,
		document.DefaultConfig(),
	)

	if err != nil {
		f.Fatal(err)
	}

	f.Add(encoded)
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})

	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := decodeBinaryConfig(data)
		if err != nil {
			return
		}

		encoded, err := encodeBinaryConfig(nil, cfg)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryConfig(encoded)

		if err != nil || decoded != cfg {
			t.Fatal("configuration round trip mismatch")
		}
	})
}

func FuzzBinaryDocuments(f *testing.F) {
	f.Add([]byte{0, 0, 0}, uint64(1))
	f.Add([]byte{}, uint64(0))
	f.Add([]byte{1, 'a', 1, 'b', 10}, uint64(1))

	f.Fuzz(func(t *testing.T, data []byte, count uint64) {
		docs, err := decodeBinaryDocuments(data, count)
		if err != nil {
			return
		}

		encoded, err := encodeBinaryDocuments(nil, docs)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryDocuments(
			encoded,
			count,
		)

		if err != nil || !slices.Equal(decoded, docs) {
			t.Fatal("document round trip mismatch")
		}
	})
}

func FuzzBinaryDocumentRoundTrip(f *testing.F) {
	f.Add("example.com", "SearchGO", uint32(100))
	f.Add("", "", uint32(0))
	f.Add("日本語", "検索", uint32(math.MaxUint32))

	f.Fuzz(func(t *testing.T, url, title string, length uint32) {
		docs := []index.Document{
			{
				URL:    url,
				Title:  title,
				Length: length,
			},
		}

		encoded, err := encodeBinaryDocuments(nil, docs)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodeBinaryDocuments(encoded, 1)

		if err != nil || !slices.Equal(decoded, docs) {
			t.Fatal("document round trip mismatch")
		}
	})
}
