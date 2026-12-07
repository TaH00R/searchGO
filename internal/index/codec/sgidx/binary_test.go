package sgidx

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func TestBinaryIndexRoundTrip(t *testing.T) {
	original := indextest.SampleIndex()
	cfg := document.DefaultConfig()

	data, err := MarshalBinary(original, cfg)
	if err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := UnmarshalBinary(data)
	if err != nil {
		t.Fatal(err)
	}

	if decodedConfig != cfg {
		t.Fatal("configuration mismatch")
	}

	indextest.AssertEqual(t, original, decoded)
}

func TestBinaryIndexEmpty(t *testing.T) {
	original := index.New()
	cfg := document.DefaultConfig()

	data, err := MarshalBinary(original, cfg)
	if err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := UnmarshalBinary(data)
	if err != nil {
		t.Fatal(err)
	}

	if decodedConfig != cfg {
		t.Fatal("configuration mismatch")
	}

	if decoded.DocumentCount() != 0 ||
		decoded.VocabularySize() != 0 {
		t.Fatal("expected empty index")
	}

	terms, _ := decoded.CodecData(snapshot.Access{})
	if terms == nil {
		t.Fatal("nil terms map")
	}
}

func TestBinaryIndexDeterministic(t *testing.T) {
	idx := indextest.SampleIndex()
	cfg := document.DefaultConfig()

	expected, err := MarshalBinary(idx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 100; i++ {
		actual, err := MarshalBinary(idx, cfg)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(actual, expected) {
			t.Fatal("non-deterministic serialization")
		}
	}
}

func TestBinaryIndexSaveLoad(t *testing.T) {
	idx := indextest.SampleIndex()
	cfg := document.DefaultConfig()

	var buffer bytes.Buffer

	if err := SaveBinary(idx, &buffer, cfg); err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := LoadBinary(&buffer)
	if err != nil {
		t.Fatal(err)
	}

	if cfg != decodedConfig {
		t.Fatal("configuration mismatch")
	}

	indextest.AssertEqual(t, idx, decoded)
}

func TestBinaryIndexCorruption(t *testing.T) {
	idx := indextest.SampleIndex()

	data, err := MarshalBinary(idx,
		document.DefaultConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	for i := binaryHeaderSize; i < len(data); i++ {
		corrupted := slices.Clone(data)
		corrupted[i] ^= 0x01

		_, _, err := UnmarshalBinary(corrupted)

		if !errors.Is(err, ErrChecksum) {
			t.Fatalf(
				"offset %d: expected checksum error, got %v",
				i, err,
			)
		}
	}
}

func TestBinaryIndexTruncated(t *testing.T) {
	data, err := MarshalBinary(indextest.SampleIndex(),
		document.DefaultConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < len(data); i++ {
		_, _, err := UnmarshalBinary(data[:i])

		if err == nil {
			t.Fatalf("accepted truncated file of size %d", i)
		}
	}
}

func TestBinaryIndexTrailingData(t *testing.T) {
	data, err := MarshalBinary(indextest.SampleIndex(),
		document.DefaultConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	data = append(data, 0)

	_, _, err = UnmarshalBinary(data)

	if !errors.Is(err, errBinarySize) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, err = LoadBinary(bytes.NewReader(data))

	if !errors.Is(err, errBinaryTrailingData) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBinaryIndexLimits(t *testing.T) {
	data, err := MarshalBinary(indextest.SampleIndex(),
		document.DefaultConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		set  func(*BinaryLoadLimits)
	}{
		{
			"FileSize",
			func(l *BinaryLoadLimits) {
				l.MaxFileSize = 128
			},
		},
		{
			"Documents",
			func(l *BinaryLoadLimits) {
				l.MaxDocuments = 1
			},
		},
		{
			"Terms",
			func(l *BinaryLoadLimits) {
				l.MaxTerms = 1
			},
		},
		{
			"Postings",
			func(l *BinaryLoadLimits) {
				l.MaxPostings = 1
			},
		},
		{
			"TermLength",
			func(l *BinaryLoadLimits) {
				l.MaxTermLength = 1
			},
		},
		{
			"TermBytes",
			func(l *BinaryLoadLimits) {
				l.MaxTermBytes = 1
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limits := DefaultBinaryLoadLimits()
			tt.set(&limits)

			_, _, err := UnmarshalBinaryWithLimits(
				data,
				limits,
			)

			if !errors.Is(err, errBinaryResourceLimit) {
				t.Fatalf("unexpected error: %v", err)
			}

			_, _, err = LoadBinaryWithLimits(
				bytes.NewReader(data),
				limits,
			)

			if !errors.Is(err, errBinaryResourceLimit) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestBinaryIndexInvalidDocumentID(t *testing.T) {
	terms, documents := indextest.SampleData()

	terms["invalid"] = []index.Posting{
		{DocID: 1000, Frequency: 1},
	}

	_, err := MarshalBinary(index.Restore(terms, documents),
		document.DefaultConfig(),
	)

	if !errors.Is(err, ErrDocumentID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBinaryIndexChecksum(t *testing.T) {
	if got := calculateBinaryChecksum([]byte("123456789")); got != 0xe3069283 {
		t.Fatalf("unexpected checksum: %08x", got)
	}
}

type binaryShortWriter struct{}

func (binaryShortWriter) Write(p []byte) (int, error) {
	return len(p) / 2, nil
}

func TestBinaryIndexShortWrite(t *testing.T) {
	err := SaveBinary(indextest.SampleIndex(),
		binaryShortWriter{},
		document.DefaultConfig(),
	)

	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func FuzzBinaryIndex(f *testing.F) {
	seed, err := MarshalBinary(indextest.SampleIndex(),
		document.DefaultConfig(),
	)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte(Magic))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}

		limits := BinaryLoadLimits{
			MaxFileSize:   1 << 20,
			MaxDocuments:  10000,
			MaxTerms:      10000,
			MaxPostings:   100000,
			MaxTermLength: 4096,
			MaxTermBytes:  1 << 20,
		}

		decoded, cfg, err := UnmarshalBinaryWithLimits(
			data,
			limits,
		)
		if err != nil {
			return
		}

		encoded, err := MarshalBinary(decoded, cfg)
		if err != nil {
			t.Fatal(err)
		}

		roundTrip, roundConfig, err :=
			UnmarshalBinaryWithLimits(encoded, limits)

		if err != nil {
			t.Fatal(err)
		}

		if cfg != roundConfig {
			t.Fatal("configuration mismatch")
		}

		indextest.AssertEqual(t, decoded, roundTrip)
	})
}

func FuzzBinaryIndexPayload(f *testing.F) {
	seed, err := MarshalBinary(indextest.SampleIndex(),
		document.DefaultConfig(),
	)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(seed)

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < binaryHeaderSize+binaryFooterSize ||
			len(data) > 1<<20 {
			return
		}

		repaired := slices.Clone(data[:len(data)-binaryFooterSize])
		repaired = appendBinaryChecksum(repaired)

		limits := BinaryLoadLimits{
			MaxFileSize:   1 << 20,
			MaxDocuments:  10000,
			MaxTerms:      10000,
			MaxPostings:   100000,
			MaxTermLength: 4096,
			MaxTermBytes:  1 << 20,
		}

		idx, cfg, err := UnmarshalBinaryWithLimits(
			repaired,
			limits,
		)
		if err != nil {
			return
		}

		encoded, err := MarshalBinary(idx, cfg)
		if err != nil {
			t.Fatal(err)
		}

		decoded, roundConfig, err :=
			UnmarshalBinaryWithLimits(encoded, limits)

		if err != nil {
			t.Fatal(err)
		}

		if cfg != roundConfig {
			t.Fatal("configuration mismatch")
		}

		indextest.AssertEqual(t, idx, decoded)
	})
}
