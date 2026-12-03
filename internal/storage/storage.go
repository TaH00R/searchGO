package storage

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

var ErrStorageClosed = errors.New("storage is closed")

type Document struct {
	ID          uint64    `json:"id"`
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Text        string    `json:"text"`
	Headings    []string  `json:"headings,omitempty"`
	Language    string    `json:"language,omitempty"`
	Length      uint32    `json:"length,omitempty"`
	Fingerprint string    `json:"fingerprint,omitempty"`
	Links       []string  `json:"links"`
	ContentHash string    `json:"content_hash"`
	Depth       int       `json:"depth"`
	FetchedAt   time.Time `json:"fetched_at"`
	Size        int       `json:"size"`
}

type Storage struct {
	mu sync.RWMutex

	file    *os.File
	writer  *bufio.Writer
	encoder *json.Encoder

	nextID uint64
	hashes map[string]struct{}

	closed   bool
	closeErr error
	writeErr error
}

func NewStorage(path string) (*Storage, error) {
	file, err := os.Create(path)

	if err != nil {
		return nil, err
	}

	return newStorageFromFile(file), nil
}

func NewExclusiveStorage(path string) (*Storage, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return nil, err
	}
	return newStorageFromFile(file), nil
}

func newStorageFromFile(file *os.File) *Storage {
	writer := bufio.NewWriterSize(
		file,
		64*1024,
	)

	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	return &Storage{
		file:    file,
		writer:  writer,
		encoder: encoder,
		nextID:  1,
		hashes:  make(map[string]struct{}),
	}
}

func OpenRecoveredStorage(
	path string,
) (*Storage, error) {
	file, err := os.OpenFile(
		path,
		os.O_RDWR,
		0,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"opening existing storage: %w",
			err,
		)
	}

	result, err := repairDocumentFile(file)

	if err != nil {
		return nil, errors.Join(err, file.Close())
	}

	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		return nil, errors.Join(err, file.Close())
	}

	if err := file.Sync(); err != nil {
		return nil, errors.Join(err, file.Close())
	}

	storage := newStorageFromFile(file)

	storage.nextID = result.Recovery.NextID
	storage.hashes = result.Recovery.Hashes

	return storage, nil
}

func NormalizeContent(content string) string {
	return strings.Join(
		strings.Fields(content),
		" ",
	)
}

func ContentHash(content string) string {
	normalized := NormalizeContent(content)
	hash := sha256.Sum256([]byte(normalized))

	return hex.EncodeToString(hash[:])
}

func (s *Storage) HasContent(hash string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, exists := s.hashes[hash]

	return exists
}

func (s *Storage) Save(doc Document) (bool, error) {
	if doc.ContentHash == "" {
		doc.ContentHash = ContentHash(doc.Text)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return false, ErrStorageClosed
	}

	if s.writeErr != nil {
		return false, s.writeErr
	}

	if _, exists := s.hashes[doc.ContentHash]; exists {
		return false, nil
	}

	doc.ID = s.nextID

	if err := s.encoder.Encode(doc); err != nil {
		s.writeErr = err
		return false, err
	}

	s.hashes[doc.ContentHash] = struct{}{}
	s.nextID++

	return true, nil
}

func (s *Storage) Count() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.nextID - 1
}

func (s *Storage) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.flushLocked()
}

func (s *Storage) flushLocked() error {
	if s.closed {
		return ErrStorageClosed
	}

	if s.writeErr != nil {
		return s.writeErr
	}

	if err := s.writer.Flush(); err != nil {
		s.writeErr = err
		return err
	}

	return nil
}

func (s *Storage) Sync() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.flushLocked(); err != nil {
		return err
	}

	if err := s.file.Sync(); err != nil {
		s.writeErr = err
		return err
	}

	return nil
}

func (s *Storage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return s.closeErr
	}

	s.closed = true

	flushErr := s.writer.Flush()
	closeErr := s.file.Close()

	s.closeErr = errors.Join(
		s.writeErr,
		flushErr,
		closeErr,
	)

	return s.closeErr
}
