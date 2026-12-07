package index

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"search-engine/internal/document"
)

type IndexFormat string

const (
	FormatGOB   IndexFormat = "gob"
	FormatSGIDX IndexFormat = "sgidx"
)

var errUnsupportedIndexFormat = errors.New(
	"unsupported index format",
)

func DetectFormat(
	reader *bufio.Reader,
) (IndexFormat, error) {
	header, err := reader.Peek(len(binaryMagic))

	if len(header) == len(binaryMagic) &&
		bytes.Equal(header, []byte(binaryMagic)) {
		return FormatSGIDX, nil
	}

	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	return FormatGOB, nil
}

func LoadAuto(
	input io.Reader,
) (*InvertedIndex, document.Config, error) {
	reader := bufio.NewReader(input)

	format, err := DetectFormat(reader)
	if err != nil {
		return nil, document.Config{}, err
	}

	switch format {
	case FormatSGIDX:
		return LoadBinary(reader)

	case FormatGOB:
		return Load(reader)

	default:
		return nil, document.Config{},
			errUnsupportedIndexFormat
	}
}

func LoadFile(
	path string,
) (*InvertedIndex, document.Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, document.Config{}, fmt.Errorf(
			"open index: %w", err,
		)
	}

	defer file.Close()

	return LoadAuto(file)
}

func (idx *InvertedIndex) SaveFile(
	path string,
	cfg document.Config,
	format IndexFormat,
) error {
	switch format {
	case FormatGOB, FormatSGIDX:
	default:
		return errUnsupportedIndexFormat
	}

	return publishIndexFile(
		path,
		func(output io.Writer) error {
			switch format {
			case FormatSGIDX:
				return idx.SaveBinary(output, cfg)

			case FormatGOB:
				return idx.Save(output, cfg)

			default:
				return errUnsupportedIndexFormat
			}
		},
	)
}

func publishIndexFile(
	path string,
	write func(io.Writer) error,
) error {
	directory := filepath.Dir(path)

	if err := os.MkdirAll(directory, 0755); err != nil {
		return fmt.Errorf(
			"create index directory: %w", err,
		)
	}

	file, err := os.CreateTemp(
		directory,
		".sgidx-*.tmp",
	)
	if err != nil {
		return fmt.Errorf(
			"create temporary index: %w", err,
		)
	}

	tempPath := file.Name()
	closed := false
	published := false

	defer func() {
		if !closed {
			file.Close()
		}

		if !published {
			os.Remove(tempPath)
		}
	}()

	if err := write(file); err != nil {
		return fmt.Errorf("write index: %w", err)
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync index: %w", err)
	}

	err = file.Close()
	closed = true

	if err != nil {
		return fmt.Errorf("close index: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("publish index: %w", err)
	}

	published = true

	return nil
}
