package index

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"search-engine/internal/document"
)

func TestPersistenceFormatDetection(t *testing.T) {
	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	var gobData bytes.Buffer

	if err := idx.Save(&gobData, cfg); err != nil {
		t.Fatal(err)
	}

	binaryData, err := idx.MarshalBinary(cfg)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		data []byte
		want IndexFormat
	}{
		{
			"GOB",
			gobData.Bytes(),
			FormatGOB,
		},
		{
			"SGIDX",
			binaryData,
			FormatSGIDX,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := bufio.NewReader(
				bytes.NewReader(tt.data),
			)

			format, err := DetectFormat(reader)
			if err != nil {
				t.Fatal(err)
			}

			if format != tt.want {
				t.Fatalf(
					"expected %s, got %s",
					tt.want,
					format,
				)
			}

			remaining, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(remaining, tt.data) {
				t.Fatal("format detection consumed data")
			}
		})
	}
}

func TestPersistenceLoadAuto(t *testing.T) {
	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	var gobData bytes.Buffer

	if err := idx.Save(&gobData, cfg); err != nil {
		t.Fatal(err)
	}

	binaryData, err := idx.MarshalBinary(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, data := range [][]byte{
		gobData.Bytes(),
		binaryData,
	} {
		decoded, decodedConfig, err :=
			LoadAuto(bytes.NewReader(data))

		if err != nil {
			t.Fatal(err)
		}

		if decodedConfig != cfg {
			t.Fatal("configuration mismatch")
		}

		assertBinaryIndexEqual(t, idx, decoded)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	for _, format := range []IndexFormat{
		FormatGOB,
		FormatSGIDX,
	} {
		t.Run(string(format), func(t *testing.T) {
			path := filepath.Join(
				t.TempDir(),
				"index."+string(format),
			)

			if err := idx.SaveFile(
				path,
				cfg,
				format,
			); err != nil {
				t.Fatal(err)
			}

			decoded, decodedConfig, err :=
				LoadFile(path)

			if err != nil {
				t.Fatal(err)
			}

			if decodedConfig != cfg {
				t.Fatal("configuration mismatch")
			}

			assertBinaryIndexEqual(
				t,
				idx,
				decoded,
			)
		})
	}
}

func TestPersistenceReplace(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"index.sgidx",
	)

	cfg := document.DefaultConfig()
	first := sampleBinaryIndex()

	if err := first.SaveFile(
		path, cfg, FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	second := sampleBinaryIndex()

	second.documents[0].Title = "Updated title"

	if err := second.SaveFile(
		path, cfg, FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	decoded, _, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	assertBinaryIndexEqual(t, second, decoded)
}

func TestPersistenceFailedWritePreservesIndex(
	t *testing.T,
) {
	directory := t.TempDir()

	path := filepath.Join(
		directory,
		"index.sgidx",
	)

	idx := sampleBinaryIndex()
	cfg := document.DefaultConfig()

	if err := idx.SaveFile(
		path, cfg, FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	expectedErr := errors.New("simulated write failure")

	err = publishIndexFile(
		path,
		func(output io.Writer) error {
			if _, err := output.Write(
				[]byte("incomplete data"),
			); err != nil {
				return err
			}

			return expectedErr
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("existing index was modified")
	}

	decoded, _, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	assertBinaryIndexEqual(t, idx, decoded)

	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 1 {
		t.Fatal("temporary file was not cleaned up")
	}
}

func TestPersistenceInvalidIndexPreservesFile(
	t *testing.T,
) {
	path := filepath.Join(
		t.TempDir(),
		"index.sgidx",
	)

	cfg := document.DefaultConfig()
	idx := sampleBinaryIndex()

	if err := idx.SaveFile(
		path, cfg, FormatSGIDX,
	); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	idx.terms["invalid"] = []Posting{
		{
			DocID:     10000,
			Frequency: 1,
		},
	}

	err = idx.SaveFile(path, cfg, FormatSGIDX)

	if !errors.Is(err, errBinaryDocumentID) {
		t.Fatalf("unexpected error: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("existing index was modified")
	}
}

func TestPersistenceUnsupportedFormat(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"index.invalid",
	)

	err := sampleBinaryIndex().SaveFile(
		path,
		document.DefaultConfig(),
		IndexFormat("invalid"),
	)

	if !errors.Is(err, errUnsupportedIndexFormat) {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected output file")
	}
}

func TestPersistenceCorruptedSGIDX(t *testing.T) {
	data, err := sampleBinaryIndex().MarshalBinary(
		document.DefaultConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	data = slices.Clone(data)
	data[len(data)-1] ^= 1

	_, _, err = LoadAuto(bytes.NewReader(data))

	if !errors.Is(err, errBinaryChecksum) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPersistenceMissingFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"missing.sgidx",
	)

	_, _, err := LoadFile(path)

	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPersistenceInvalidInput(t *testing.T) {
	for _, data := range [][]byte{
		nil,
		{},
		[]byte("not an index"),
		[]byte(binaryMagic),
	} {
		_, _, err := LoadAuto(bytes.NewReader(data))

		if err == nil {
			t.Fatal("invalid index accepted")
		}
	}
}
