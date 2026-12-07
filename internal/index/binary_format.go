package index

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	binaryMagic          = "SGIDX\x00\x00\x00"
	binaryFormatVersion  = uint32(1)
	binaryHeaderSize     = 128
	binaryFooterSize     = 4
	binarySupportedFlags = uint32(0)
)

var (
	errBinaryMagic   = errors.New("invalid SGIDX signature")
	errBinaryVersion = errors.New("unsupported SGIDX version")
	errBinaryHeader  = errors.New("invalid SGIDX header")
	errBinaryFlags   = errors.New("unsupported SGIDX flags")
	errBinarySection = errors.New("invalid SGIDX section")
	errBinarySize    = errors.New("invalid SGIDX file size")
	errBinaryCount   = errors.New("invalid SGIDX count")
)

type binarySection struct {
	Offset uint64
	Length uint64
}

type binaryHeader struct {
	Version       uint32
	Flags         uint32
	DocumentCount uint64
	TermCount     uint64
	PostingCount  uint64

	Config     binarySection
	Documents  binarySection
	Dictionary binarySection
	Postings   binarySection

	FooterOffset uint64
	FileSize     uint64
}

func putBinarySection(dst []byte, section binarySection) {
	binary.LittleEndian.PutUint64(dst[0:8], section.Offset)
	binary.LittleEndian.PutUint64(dst[8:16], section.Length)
}

func readBinarySection(src []byte) binarySection {
	return binarySection{
		Offset: binary.LittleEndian.Uint64(src[0:8]),
		Length: binary.LittleEndian.Uint64(src[8:16]),
	}
}

func (h binaryHeader) validate() error {
	if h.Version != binaryFormatVersion {
		return fmt.Errorf("%w: %d", errBinaryVersion, h.Version)
	}

	if h.Flags & ^binarySupportedFlags != 0 {
		return fmt.Errorf("%w: 0x%x", errBinaryFlags, h.Flags)
	}

	if h.FileSize < binaryHeaderSize+binaryFooterSize {
		return errBinarySize
	}

	if h.FooterOffset != h.FileSize-binaryFooterSize {
		return errBinarySize
	}

	if h.DocumentCount > uint64(math.MaxUint32)+1 {
		return errBinaryCount
	}

	if h.TermCount > h.PostingCount {
		return errBinaryCount
	}

	if h.DocumentCount == 0 && h.PostingCount != 0 {
		return errBinaryCount
	}

	sections := [...]binarySection{
		h.Config,
		h.Documents,
		h.Dictionary,
		h.Postings,
	}

	expected := uint64(binaryHeaderSize)

	for i, section := range sections {
		if section.Offset != expected {
			return fmt.Errorf(
				"%w: section %d offset",
				errBinarySection,
				i,
			)
		}

		if section.Offset > h.FooterOffset {
			return fmt.Errorf(
				"%w: section %d bounds",
				errBinarySection,
				i,
			)
		}

		if section.Length > h.FooterOffset-section.Offset {
			return fmt.Errorf(
				"%w: section %d length",
				errBinarySection,
				i,
			)
		}

		expected = section.Offset + section.Length
	}

	if expected != h.FooterOffset {
		return errBinarySection
	}

	if h.PostingCount > h.Postings.Length/2 {
		return errBinaryCount
	}

	if h.PostingCount == 0 && h.Postings.Length != 0 {
		return errBinaryCount
	}

	return nil
}

func encodeBinaryHeader(h binaryHeader) ([binaryHeaderSize]byte, error) {
	var dst [binaryHeaderSize]byte

	if err := h.validate(); err != nil {
		return dst, err
	}

	copy(dst[0:8], binaryMagic)

	binary.LittleEndian.PutUint32(dst[8:12], h.Version)
	binary.LittleEndian.PutUint32(dst[12:16], binaryHeaderSize)
	binary.LittleEndian.PutUint32(dst[16:20], h.Flags)

	binary.LittleEndian.PutUint64(dst[24:32], h.DocumentCount)
	binary.LittleEndian.PutUint64(dst[32:40], h.TermCount)
	binary.LittleEndian.PutUint64(dst[40:48], h.PostingCount)

	putBinarySection(dst[48:64], h.Config)
	putBinarySection(dst[64:80], h.Documents)
	putBinarySection(dst[80:96], h.Dictionary)
	putBinarySection(dst[96:112], h.Postings)

	binary.LittleEndian.PutUint64(dst[112:120], h.FooterOffset)
	binary.LittleEndian.PutUint64(dst[120:128], h.FileSize)

	return dst, nil
}

func decodeBinaryHeader(src []byte) (binaryHeader, error) {
	if len(src) < binaryHeaderSize {
		return binaryHeader{}, errBinaryHeader
	}

	if string(src[0:8]) != binaryMagic {
		return binaryHeader{}, errBinaryMagic
	}

	if binary.LittleEndian.Uint32(src[12:16]) != binaryHeaderSize {
		return binaryHeader{}, errBinaryHeader
	}

	if binary.LittleEndian.Uint32(src[20:24]) != 0 {
		return binaryHeader{}, errBinaryHeader
	}

	h := binaryHeader{
		Version:       binary.LittleEndian.Uint32(src[8:12]),
		Flags:         binary.LittleEndian.Uint32(src[16:20]),
		DocumentCount: binary.LittleEndian.Uint64(src[24:32]),
		TermCount:     binary.LittleEndian.Uint64(src[32:40]),
		PostingCount:  binary.LittleEndian.Uint64(src[40:48]),

		Config:     readBinarySection(src[48:64]),
		Documents:  readBinarySection(src[64:80]),
		Dictionary: readBinarySection(src[80:96]),
		Postings:   readBinarySection(src[96:112]),

		FooterOffset: binary.LittleEndian.Uint64(src[112:120]),
		FileSize:     binary.LittleEndian.Uint64(src[120:128]),
	}

	if err := h.validate(); err != nil {
		return binaryHeader{}, err
	}

	return h, nil
}
