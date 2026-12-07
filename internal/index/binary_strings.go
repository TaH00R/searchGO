package index

import "strings"

type binaryStringArena struct {
	builder strings.Builder
}

func (a *binaryStringArena) grow(size int) {
	a.builder.Grow(size)
}

func (a *binaryStringArena) appendBytes(value []byte) string {
	if len(value) == 0 {
		return ""
	}

	start := a.builder.Len()

	a.builder.Write(value)

	return a.builder.String()[start:]
}

func (a *binaryStringArena) appendParts(
	prefix string,
	suffix []byte,
) string {
	if len(prefix) == 0 && len(suffix) == 0 {
		return ""
	}

	start := a.builder.Len()

	a.builder.WriteString(prefix)
	a.builder.Write(suffix)

	return a.builder.String()[start:]
}

func (a *binaryStringArena) readString(
	decoder *binaryDecoder,
) string {
	size := decoder.readUint32()
	value := decoder.readBytes(uint64(size))

	if decoder.err != nil {
		return ""
	}

	return a.appendBytes(value)
}
