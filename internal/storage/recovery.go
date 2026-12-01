package storage

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"search-engine/internal/urlutil"
)

const MaxRecoveryRecordBytes = 64 * 1024 * 1024

type StorageRecovery struct {
	Documents     uint64
	NextID        uint64
	Hashes        map[string]struct{}
	URLs          map[string]struct{}
	ValidBytes    int64
	TrailingBytes int64
	Records       map[string]RecoveredDocument
}

type StorageRepairResult struct {
	Recovery     StorageRecovery
	RemovedBytes int64
	Repaired     bool
}

type RecoveredDocument struct {
	ID          uint64
	ContentHash string
}

func readRecoveryLine(
	reader *bufio.Reader,
) ([]byte, error) {
	var line []byte

	for {
		fragment, err := reader.ReadSlice('\n')

		if len(fragment) >
			MaxRecoveryRecordBytes-len(line) {

			return nil, fmt.Errorf(
				"document record exceeds recovery size limit",
			)
		}

		line = append(line, fragment...)

		if err == bufio.ErrBufferFull {
			continue
		}

		return line, err
	}
}

func validateRecoveredDocument(
	doc Document,
	state *StorageRecovery,
) error {
	if doc.ID != state.NextID {
		return fmt.Errorf(
			"invalid document ID: got %d, expected %d",
			doc.ID,
			state.NextID,
		)
	}

	normalized, err := urlutil.NormalizeURL(doc.URL)

	if err != nil {
		return fmt.Errorf(
			"invalid stored document URL: %w",
			err,
		)
	}

	if normalized != doc.URL {
		return fmt.Errorf(
			"stored URL is not normalized: %s",
			doc.URL,
		)
	}

	expectedHash := ContentHash(doc.Text)

	if doc.ContentHash != expectedHash {
		return fmt.Errorf(
			"content hash mismatch for document %d",
			doc.ID,
		)
	}

	if _, exists := state.Hashes[doc.ContentHash]; exists {
		return fmt.Errorf(
			"duplicate content hash for document %d",
			doc.ID,
		)
	}

	if doc.ID == ^uint64(0) {
		return fmt.Errorf(
			"document ID capacity exhausted",
		)
	}

	return nil
}

func scanDocumentRecords(
	source io.Reader,
) (StorageRecovery, error) {
	state := StorageRecovery{
		NextID:  1,
		Hashes:  make(map[string]struct{}),
		URLs:    make(map[string]struct{}),
		Records: make(map[string]RecoveredDocument),
	}

	reader := bufio.NewReaderSize(
		source,
		64*1024,
	)

	for {
		line, err := readRecoveryLine(reader)

		if err == io.EOF {
			state.TrailingBytes = int64(len(line))

			return state, nil
		}

		if err != nil {
			return state, fmt.Errorf(
				"reading record at byte %d: %w",
				state.ValidBytes,
				err,
			)
		}

		var doc Document

		if err := json.Unmarshal(line, &doc); err != nil {
			return state, fmt.Errorf(
				"invalid JSON at byte %d: %w",
				state.ValidBytes,
				err,
			)
		}

		if err := validateRecoveredDocument(
			doc,
			&state,
		); err != nil {
			return state, fmt.Errorf(
				"invalid document at byte %d: %w",
				state.ValidBytes,
				err,
			)
		}

		state.Hashes[doc.ContentHash] = struct{}{}
		state.URLs[doc.URL] = struct{}{}
		state.Records[doc.URL] = RecoveredDocument{
			ID:          doc.ID,
			ContentHash: doc.ContentHash,
		}

		state.Documents++
		state.NextID = doc.ID + 1

		state.ValidBytes += int64(len(line))
	}
}

func InspectDocumentStorage(
	path string,
) (StorageRecovery, error) {
	file, err := os.Open(path)

	if err != nil {
		return StorageRecovery{}, err
	}

	defer file.Close()

	return scanDocumentRecords(file)
}

func repairDocumentFile(
	file *os.File,
) (StorageRepairResult, error) {
	var result StorageRepairResult

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return result, fmt.Errorf(
			"seeking document file: %w",
			err,
		)
	}

	state, err := scanDocumentRecords(file)

	result.Recovery = state

	if err != nil {
		return result, fmt.Errorf(
			"document recovery scan failed: %w",
			err,
		)
	}

	info, err := file.Stat()

	if err != nil {
		return result, err
	}

	expectedSize :=
		state.ValidBytes + state.TrailingBytes

	if info.Size() != expectedSize {
		return result, fmt.Errorf(
			"document file size changed during recovery",
		)
	}

	if state.TrailingBytes == 0 {
		return result, nil
	}

	removedBytes := state.TrailingBytes

	if err := file.Truncate(state.ValidBytes); err != nil {
		return result, fmt.Errorf(
			"truncating incomplete document: %w",
			err,
		)
	}

	result.Repaired = true
	result.RemovedBytes = removedBytes
	result.Recovery.TrailingBytes = 0

	if err := file.Sync(); err != nil {
		return result, fmt.Errorf(
			"synchronizing repaired document file: %w",
			err,
		)
	}

	return result, nil
}

func RepairDocumentStorage(
	path string,
) (result StorageRepairResult, err error) {
	file, err := os.OpenFile(
		path,
		os.O_RDWR,
		0,
	)

	if err != nil {
		return result, err
	}

	defer func() {
		err = errors.Join(err, file.Close())
	}()

	return repairDocumentFile(file)
}
