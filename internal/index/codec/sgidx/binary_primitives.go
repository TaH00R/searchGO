package sgidx

import (
	"encoding/binary"
	"errors"
	"math"

	postingscodec "search-engine/internal/index/postings"
)

var (
	errBinaryTruncated    = errors.New("truncated binary data")
	errBinaryStringSize   = errors.New("invalid binary string size")
	errBinaryBoolean      = errors.New("invalid binary boolean")
	errBinaryTrailingData = errors.New("trailing binary data")
	errBinaryInteger      = errors.New("binary integer overflow")
)

type binaryEncoder struct {
	data []byte
	err  error
}

func (e *binaryEncoder) writeByte(value byte) {
	if e.err != nil {
		return
	}

	e.data = append(e.data, value)
}

func (e *binaryEncoder) writeBool(value bool) {
	if value {
		e.writeByte(1)
	} else {
		e.writeByte(0)
	}
}

func (e *binaryEncoder) writeUint32(value uint32) {
	if e.err != nil {
		return
	}

	e.data = postingscodec.AppendUint32(e.data, value)
}

func (e *binaryEncoder) writeUint64(value uint64) {
	if e.err != nil {
		return
	}

	e.data = binary.AppendUvarint(e.data, value)
}

func (e *binaryEncoder) writeString(value string) {
	if e.err != nil {
		return
	}

	if uint64(len(value)) > math.MaxUint32 {
		e.err = errBinaryStringSize
		return
	}

	e.writeUint32(uint32(len(value)))
	e.data = append(e.data, value...)
}

func (e *binaryEncoder) writeBytes(value []byte) {
	if e.err != nil {
		return
	}

	e.data = append(e.data, value...)
}

type binaryDecoder struct {
	data []byte
	err  error
}

func (d *binaryDecoder) readByte() byte {
	if d.err != nil {
		return 0
	}

	if len(d.data) == 0 {
		d.err = errBinaryTruncated
		return 0
	}

	value := d.data[0]
	d.data = d.data[1:]

	return value
}

func (d *binaryDecoder) readBool() bool {
	value := d.readByte()

	if d.err != nil {
		return false
	}

	if value > 1 {
		d.err = errBinaryBoolean
		return false
	}

	return value == 1
}

func (d *binaryDecoder) readUint32() uint32 {
	if d.err != nil {
		return 0
	}

	value, n, err := postingscodec.DecodeUint32(d.data)

	if err != nil {
		d.err = err
		return 0
	}

	d.data = d.data[n:]

	return value
}

func (d *binaryDecoder) readUint64() uint64 {
	if d.err != nil {
		return 0
	}

	value, n := binary.Uvarint(d.data)

	if n < 0 || (n == 0 && len(d.data) >= 10) {
		d.err = errBinaryInteger
		return 0
	}

	if n == 0 {
		d.err = errBinaryTruncated
		return 0
	}

	d.data = d.data[n:]

	return value
}

func (d *binaryDecoder) readBytes(size uint64) []byte {
	if d.err != nil {
		return nil
	}

	if size > uint64(len(d.data)) {
		d.err = errBinaryTruncated
		return nil
	}

	n := int(size)

	value := d.data[:n:n]
	d.data = d.data[n:]

	return value
}

func (d *binaryDecoder) readString() string {
	size := d.readUint32()
	value := d.readBytes(uint64(size))

	if d.err != nil {
		return ""
	}

	return string(value)
}

func (d *binaryDecoder) finish() error {
	if d.err != nil {
		return d.err
	}

	if len(d.data) != 0 {
		return errBinaryTrailingData
	}

	return nil
}
