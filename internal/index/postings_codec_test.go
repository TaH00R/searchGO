package index

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"
)

func TestPostingsCodec(t *testing.T) {
	tests := []struct {
		name     string
		postings []Posting
	}{
		{
			name: "Empty",
		},
		{
			name: "Single",
			postings: []Posting{
				{DocID: 0, Frequency: 1},
			},
		},
		{
			name: "Sequential",
			postings: []Posting{
				{0, 1},
				{1, 2},
				{2, 3},
				{3, 4},
			},
		},
		{
			name: "Sparse",
			postings: []Posting{
				{100, 1},
				{1000, 2},
				{10000, 3},
				{60000, 4},
			},
		},
		{
			name: "Maximum",
			postings: []Posting{
				{0, 1},
				{math.MaxUint32, math.MaxUint32},
			},
		},
		{
			name: "Mixed",
			postings: []Posting{
				{0, 1},
				{127, 128},
				{128, 1},
				{16384, 300},
				{60000, 2},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, err := postingsEncodedSize(tt.postings)

			if err != nil {
				t.Fatal(err)
			}

			encoded, err := encodePostings(nil, tt.postings)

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

			decoded, err := decodePostings(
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
	postings := []Posting{
		{120, 2},
		{125, 1},
		{130, 3},
		{148, 1},
		{150, 2},
	}

	expected := []byte{
		120, 2,
		5, 1,
		5, 3,
		18, 1,
		2, 2,
	}

	encoded, err := encodePostings(nil, postings)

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
		postings []Posting
		want     error
	}{
		{
			"Duplicate",
			[]Posting{{1, 1}, {1, 2}},
			errPostingOrder,
		},
		{
			"Unsorted",
			[]Posting{{2, 1}, {1, 1}},
			errPostingOrder,
		},
		{
			"ZeroFrequency",
			[]Posting{{1, 0}},
			errPostingFrequency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := encodePostings(nil, tt.postings)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}

			_, err = postingsEncodedSize(tt.postings)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestPostingsCodecInvalidDecode(t *testing.T) {
	overflow := appendUint32(nil, math.MaxUint32)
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
			errPostingFrequency,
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
			errTruncatedVarint,
		},
		{
			"TruncatedFrequency",
			[]byte{1, 0x80},
			1,
			errTruncatedVarint,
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
			_, err := decodePostings(tt.data, tt.count)

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestPostingsCodecReuse(t *testing.T) {
	postings := []Posting{
		{0, 1},
		{10, 2},
		{100, 3},
	}

	encoded, err := encodePostings(nil, postings)

	if err != nil {
		t.Fatal(err)
	}

	buffer := make([]Posting, 0, 10)
	original := &buffer[:cap(buffer)][0]

	decoded, err := decodePostingsInto(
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
	postings := []Posting{
		{1, 2},
		{5, 3},
	}

	prefix := []byte{0xaa, 0xbb}

	encoded, err := encodePostings(
		slices.Clone(prefix),
		postings,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded[:len(prefix)], prefix) {
		t.Fatal("encoded prefix changed")
	}

	existing := []Posting{{100, 1}}

	decoded, err := decodePostingsInto(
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

	encoded, err := encodePostings(
		slices.Clone(prefix),
		[]Posting{{1, 1}, {2, 0}},
	)

	if !errors.Is(err, errPostingFrequency) {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, prefix) {
		t.Fatal("encoder did not preserve prefix")
	}

	existing := []Posting{{100, 1}}

	decoded, err := decodePostingsInto(
		slices.Clone(existing),
		[]byte{1, 1, 2, 0},
		2,
	)

	if !errors.Is(err, errPostingFrequency) {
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

		postings := make([]Posting, 0, len(data)/2)

		var docID uint32

		for i := 0; i+1 < len(data); i += 2 {
			docID += uint32(data[i]) + 1

			postings = append(postings, Posting{
				DocID:     docID,
				Frequency: uint32(data[i+1]) + 1,
			})
		}

		encoded, err := encodePostings(nil, postings)

		if err != nil {
			t.Fatal(err)
		}

		size, err := postingsEncodedSize(postings)

		if err != nil || size != len(encoded) {
			t.Fatal("encoded size mismatch")
		}

		decoded, err := decodePostings(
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
		postings, err := decodePostings(data, count)

		if err != nil {
			return
		}

		if len(postings) != count {
			t.Fatal("posting count mismatch")
		}

		encoded, err := encodePostings(nil, postings)

		if err != nil {
			t.Fatal(err)
		}

		decoded, err := decodePostings(encoded, count)

		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(decoded, postings) {
			t.Fatal("round trip mismatch")
		}
	})
}
