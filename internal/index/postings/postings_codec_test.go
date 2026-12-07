package postings

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"search-engine/internal/index"
)

func TestPostingsCodec(t *testing.T) {
	tests := []struct {
		name     string
		postings []index.Posting
	}{
		{
			name: "Empty",
		},
		{
			name: "Single",
			postings: []index.Posting{
				{DocID: 0, Frequency: 1},
			},
		},
		{
			name: "Sequential",
			postings: []index.Posting{
				{DocID: 0, Frequency: 1},
				{DocID: 1, Frequency: 2},
				{DocID: 2, Frequency: 3},
				{DocID: 3, Frequency: 4},
			},
		},
		{
			name: "Sparse",
			postings: []index.Posting{
				{DocID: 100, Frequency: 1},
				{DocID: 1000, Frequency: 2},
				{DocID: 10000, Frequency: 3},
				{DocID: 60000, Frequency: 4},
			},
		},
		{
			name: "Maximum",
			postings: []index.Posting{
				{DocID: 0, Frequency: 1},
				{DocID: math.MaxUint32, Frequency: math.MaxUint32},
			},
		},
		{
			name: "Mixed",
			postings: []index.Posting{
				{DocID: 0, Frequency: 1},
				{DocID: 127, Frequency: 128},
				{DocID: 128, Frequency: 1},
				{DocID: 16384, Frequency: 300},
				{DocID: 60000, Frequency: 2},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, err := EncodedSize(tt.postings)

			if err != nil {
				t.Fatal(err)
			}

			encoded, err := Encode(nil, tt.postings)

			if err != nil {
				t.Fatal(err)
			}

			if len(encoded) != size {
				t.Fatalf(
					"expected %d bytes, got %d",
					size,
					len(encoded),
				)
			}

			decoded, err := Decode(
				encoded,
				len(tt.postings),
			)

			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(decoded, tt.postings) {
				t.Fatalf(
					"expected %v, got %v",
					tt.postings,
					decoded,
				)
			}
		})
	}
}

func TestPostingsCodecKnownEncoding(t *testing.T) {
	postings := []index.Posting{
		{DocID: 120, Frequency: 2},
		{DocID: 125, Frequency: 1},
		{DocID: 130, Frequency: 3},
		{DocID: 148, Frequency: 1},
		{DocID: 150, Frequency: 2},
	}

	expected := []byte{
		120, 2,
		5, 1,
		5, 3,
		18, 1,
		2, 2,
	}

	encoded, err := Encode(nil, postings)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, expected) {
		t.Fatalf("expected %v, got %v", expected, encoded)
	}
}

func TestPostingsCodecInvalidEncode(t *testing.T) {
	tests := []struct {
		name     string
		postings []index.Posting
		want     error
	}{
		{
			"Duplicate",
			[]index.Posting{{DocID: 1, Frequency: 1}, {DocID: 1, Frequency: 2}},
			errPostingOrder,
		},
		{
			"Unsorted",
			[]index.Posting{{DocID: 2, Frequency: 1}, {DocID: 1, Frequency: 1}},
			errPostingOrder,
		},
		{
			"ZeroFrequency",
			[]index.Posting{{DocID: 1, Frequency: 0}},
			ErrPostingFrequency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Encode(nil, tt.postings)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}

			_, err = EncodedSize(tt.postings)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestPostingsCodecInvalidDecode(t *testing.T) {
	overflow := AppendUint32(nil, math.MaxUint32)
	overflow = append(overflow, 1, 1, 1)

	tests := []struct {
		name  string
		data  []byte
		count int
		want  error
	}{
		{
			"NegativeCount",
			nil,
			-1,
			errPostingCount,
		},
		{
			"ExcessiveCount",
			[]byte{1, 1},
			100,
			errPostingCount,
		},
		{
			"Duplicate",
			[]byte{1, 1, 0, 1},
			2,
			errPostingOrder,
		},
		{
			"ZeroFrequency",
			[]byte{1, 0},
			1,
			ErrPostingFrequency,
		},
		{
			"Overflow",
			overflow,
			2,
			errPostingOverflow,
		},
		{
			"TrailingData",
			[]byte{1, 1, 0},
			1,
			errPostingTrailingData,
		},
		{
			"TruncatedGap",
			[]byte{0x80, 0x80},
			1,
			ErrTruncatedVarint,
		},
		{
			"TruncatedFrequency",
			[]byte{1, 0x80},
			1,
			ErrTruncatedVarint,
		},
		{
			"EmptyWithData",
			[]byte{0},
			0,
			errPostingTrailingData,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(tt.data, tt.count)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestPostingsCodecReuse(t *testing.T) {
	postings := []index.Posting{
		{DocID: 0, Frequency: 1},
		{DocID: 10, Frequency: 2},
		{DocID: 100, Frequency: 3},
	}

	encoded, err := Encode(nil, postings)

	if err != nil {
		t.Fatal(err)
	}

	buffer := make([]index.Posting, 0, 10)
	original := &buffer[:cap(buffer)][0]

	decoded, err := DecodeInto(
		buffer,
		encoded,
		len(postings),
	)

	if err != nil {
		t.Fatal(err)
	}

	if &decoded[0] != original {
		t.Fatal("buffer was not reused")
	}

	if !slices.Equal(decoded, postings) {
		t.Fatal("decoded postings mismatch")
	}
}

func TestPostingsCodecAppend(t *testing.T) {
	postings := []index.Posting{
		{DocID: 1, Frequency: 2},
		{DocID: 5, Frequency: 3},
	}

	prefix := []byte{0xaa, 0xbb}

	encoded, err := Encode(
		slices.Clone(prefix),
		postings,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded[:len(prefix)], prefix) {
		t.Fatal("encoded prefix changed")
	}

	existing := []index.Posting{{DocID: 100, Frequency: 1}}

	decoded, err := DecodeInto(
		slices.Clone(existing),
		encoded[len(prefix):],
		len(postings),
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := append(slices.Clone(existing), postings...)

	if !slices.Equal(decoded, expected) {
		t.Fatal("appended postings mismatch")
	}
}

func TestPostingsCodecRollback(t *testing.T) {
	prefix := []byte{0xaa, 0xbb}

	encoded, err := Encode(
		slices.Clone(prefix),
		[]index.Posting{{DocID: 1, Frequency: 1}, {DocID: 2, Frequency: 0}},
	)

	if !errors.Is(err, ErrPostingFrequency) {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, prefix) {
		t.Fatal("encoder did not preserve prefix")
	}

	existing := []index.Posting{{DocID: 100, Frequency: 1}}

	decoded, err := DecodeInto(
		slices.Clone(existing),
		[]byte{1, 1, 2, 0},
		2,
	)

	if !errors.Is(err, ErrPostingFrequency) {
		t.Fatal(err)
	}

	if !slices.Equal(decoded, existing) {
		t.Fatal("decoder did not preserve prefix")
	}
}

func FuzzPostingsRoundTrip(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4})
	f.Add([]byte{0, 0, 255, 255})
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 8192 {
			return
		}

		postings := make([]index.Posting, 0, len(data)/2)

		var docID uint32

		for i := 0; i+1 < len(data); i += 2 {
			docID += uint32(data[i]) + 1

			postings = append(postings, index.Posting{
				DocID:     docID,
				Frequency: uint32(data[i+1]) + 1,
			})
		}

		encoded, err := Encode(nil, postings)

		if err != nil {
			t.Fatal(err)
		}

		size, err := EncodedSize(postings)

		if err != nil || size != len(encoded) {
			t.Fatal("encoded size mismatch")
		}

		decoded, err := Decode(
			encoded,
			len(postings),
		)

		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(decoded, postings) {
			t.Fatal("round trip mismatch")
		}
	})
}

func FuzzPostingsDecode(f *testing.F) {
	f.Add([]byte{0, 1}, 1)
	f.Add([]byte{1, 1, 2, 2}, 2)
	f.Add([]byte{0xff}, 1)
	f.Add([]byte{}, 0)

	f.Fuzz(func(t *testing.T, data []byte, count int) {
		postings, err := Decode(data, count)

		if err != nil {
			return
		}

		if len(postings) != count {
			t.Fatal("posting count mismatch")
		}

		encoded, err := Encode(nil, postings)

		if err != nil {
			t.Fatal(err)
		}

		decoded, err := Decode(encoded, count)

		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(decoded, postings) {
			t.Fatal("round trip mismatch")
		}
	})
}
