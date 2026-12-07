package index

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
)

var (
	binaryChecksumTable = crc32.MakeTable(crc32.Castagnoli)
	errBinaryChecksum   = errors.New("SGIDX checksum mismatch")
)

func calculateBinaryChecksum(data []byte) uint32 {
	return crc32.Checksum(data, binaryChecksumTable)
}

func appendBinaryChecksum(dst []byte) []byte {
	checksum := calculateBinaryChecksum(dst)

	return binary.LittleEndian.AppendUint32(dst, checksum)
}

func verifyBinaryChecksum(data []byte) error {
	if len(data) < binaryHeaderSize+binaryFooterSize {
		return errBinarySize
	}

	offset := len(data) - binaryFooterSize

	expected := binary.LittleEndian.Uint32(data[offset:])
	actual := calculateBinaryChecksum(data[:offset])

	if expected != actual {
		return errBinaryChecksum
	}

	return nil
}
