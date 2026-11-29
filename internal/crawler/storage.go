package crawler

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"time"
)

type Document struct {
	ID          uint64    `json:"id"`
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Text        string    `json:"text"`
	Links       []string  `json:"links"`
	ContentHash string    `json:"content_hash"`
	Depth       int       `json:"depth"`
	FetchedAt   time.Time `json:"fetched_at"`
	Size        int       `json:"size"`
}

type Storage struct {
	file    *os.File
	writer  *bufio.Writer
	encoder *json.Encoder

	nextID uint64
	hashes map[string]struct{}
}

func NewStorage(path string) (*Storage, error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}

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
	}, nil
}

func ContentHash(content string) string {
	hash := sha256.Sum256([]byte(content))

	return hex.EncodeToString(hash[:])
}

func (s *Storage) HasContent(hash string) bool {
	_, exists := s.hashes[hash]

	return exists
}

func (s *Storage) Save(doc Document) (bool, error) {
	if doc.ContentHash == "" {
		doc.ContentHash = ContentHash(doc.Text)
	}

	if s.HasContent(doc.ContentHash) {
		return false, nil
	}

	doc.ID = s.nextID

	if err := s.encoder.Encode(doc); err != nil {
		return false, err
	}

	s.hashes[doc.ContentHash] = struct{}{}
	s.nextID++

	return true, nil
}

func (s *Storage) Count() uint64 {
	return s.nextID - 1
}

func (s *Storage) Flush() error {
	return s.writer.Flush()
}

func (s *Storage) Close() error {
	flushErr := s.writer.Flush()
	closeErr := s.file.Close()

	if flushErr != nil {
		return flushErr
	}

	return closeErr
}
