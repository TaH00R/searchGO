package index

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"search-engine/internal/document"
)

func sampleBinaryIndex() *InvertedIndex {
	return &InvertedIndex{
		documents: []Document{
			{"https://example.com/0", "Go", 3},
			{"https://example.com/1", "Rust", 2},
			{"https://example.com/2", "Search", 4},
			{"https://example.com/3", "Index", 1},
			{"https://example.com/4", "Engine", 5},
		},
		terms: sampleBinaryTerms(),
	}
}

func assertBinaryIndexEqual(
	t testing.TB,
	expected *InvertedIndex,
	actual *InvertedIndex,
) {
	t.Helper()

	if !slices.Equal(expected.documents, actual.documents) {
		t.Fatal("document table mismatch")
	}

	if len(expected.terms) != len(actual.terms) {
		t.Fatal("term count mismatch")
	}

	for term, postings := range expected.terms {
		decoded, exists := actual.terms[term]

		if !exists || !slices.Equal(postings, decoded) {
			t.Fatalf("postings mismatch for %q", term)
		}
	}
}

func TestBinaryIndexRoundTrip(t *testing.T) {
	original := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	data, err := original.MarshalBinary(cfg)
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

	assertBinaryIndexEqual(t, original, decoded)
}

func TestBinaryIndexEmpty(t *testing.T) {
	original := New()
	cfg := document.DefaultConfig()

	data, err := original.MarshalBinary(cfg)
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

	if len(decoded.documents) != 0 ||
		len(decoded.terms) != 0 {
		t.Fatal("expected empty index")
	}

	if decoded.terms == nil {
		t.Fatal("nil terms map")
	}
}

func TestBinaryIndexDeterministic(t *testing.T) {
	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	expected, err := idx.MarshalBinary(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 100; i++ {
		actual, err := idx.MarshalBinary(cfg)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(actual, expected) {
			t.Fatal("non-deterministic serialization")
		}
	}
}

func TestBinaryIndexSaveLoad(t *testing.T) {
	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	var buffer bytes.Buffer

	if err := idx.SaveBinary(&buffer, cfg); err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := LoadBinary(&buffer)
	if err != nil {
		t.Fatal(err)
	}

	if cfg != decodedConfig {
		t.Fatal("configuration mismatch")
	}

	assertBinaryIndexEqual(t, idx, decoded)
}

func TestBinaryIndexCorruption(t *testing.T) {
	idx := sampleBinaryIndex()

	data, err := idx.MarshalBinary(
		document.DefaultConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}

	for i := binaryHeaderSize; i < len(data); i++ {
		corrupted := slices.Clone(data)
		corrupted[i] ^= 0x01

		_, _, err := UnmarshalBinary(corrupted)

		if !errors.Is(err, errBinaryChecksum) {
			t.Fatalf(
				"offset %d: expected checksum error, got %v",
				i, err,
			)
		}
	}
}

func TestBinaryIndexTruncated(t *testing.T) {
	data, err := sampleBinaryIndex().MarshalBinary(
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
	data, err := sampleBinaryIndex().MarshalBinary(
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
	data, err := sampleBinaryIndex().MarshalBinary(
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
	idx := sampleBinaryIndex()

	idx.terms["invalid"] = []Posting{
		{1000, 1},
	}

	_, err := idx.MarshalBinary(
		document.DefaultConfig(),
	)

	if !errors.Is(err, errBinaryDocumentID) {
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
	err := sampleBinaryIndex().SaveBinary(
		binaryShortWriter{},
		document.DefaultConfig(),
	)

	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func FuzzBinaryIndex(f *testing.F) {
	seed, err := sampleBinaryIndex().MarshalBinary(
		document.DefaultConfig(),
	)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte(binaryMagic))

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

		encoded, err := decoded.MarshalBinary(cfg)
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

		assertBinaryIndexEqual(t, decoded, roundTrip)
	})
}

func FuzzBinaryIndexPayload(f *testing.F) {
	seed, err := sampleBinaryIndex().MarshalBinary(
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

		encoded, err := idx.MarshalBinary(cfg)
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

		assertBinaryIndexEqual(t, idx, decoded)
	})
}
