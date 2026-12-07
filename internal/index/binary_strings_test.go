package index

import (
	"strings"
	"testing"
)

func TestBinaryStringArena(t *testing.T) {
	var arena binaryStringArena

	arena.grow(128)

	first := arena.appendBytes([]byte("hello"))
	second := arena.appendBytes([]byte("world"))
	third := arena.appendBytes([]byte("SearchGO"))

	if first != "hello" {
		t.Fatal("first string mismatch")
	}

	if second != "world" {
		t.Fatal("second string mismatch")
	}

	if third != "SearchGO" {
		t.Fatal("third string mismatch")
	}

	if arena.builder.String() != "helloworldSearchGO" {
		t.Fatal("arena contents mismatch")
	}
}

func TestBinaryStringArenaEmpty(t *testing.T) {
	var arena binaryStringArena

	if arena.appendBytes(nil) != "" {
		t.Fatal("expected empty string")
	}

	if arena.appendParts("", nil) != "" {
		t.Fatal("expected empty string")
	}

	if arena.builder.Len() != 0 {
		t.Fatal("unexpected arena growth")
	}
}

func TestBinaryStringArenaGrowth(t *testing.T) {
	var arena binaryStringArena

	arena.grow(8)

	first := arena.appendBytes([]byte("hello"))
	second := arena.appendBytes([]byte("world"))

	for i := 0; i < 1000; i++ {
		arena.appendBytes([]byte("SearchGO"))
	}

	if first != "hello" {
		t.Fatal("first string changed after growth")
	}

	if second != "world" {
		t.Fatal("second string changed after growth")
	}
}

func TestBinaryStringArenaParts(t *testing.T) {
	var arena binaryStringArena

	first := arena.appendBytes([]byte("compute"))

	second := arena.appendParts(
		first,
		[]byte("r"),
	)

	third := arena.appendParts(
		second,
		[]byte("s"),
	)

	if first != "compute" ||
		second != "computer" ||
		third != "computers" {
		t.Fatal("front-coded strings mismatch")
	}
}

func TestBinaryStringArenaOwnership(t *testing.T) {
	var arena binaryStringArena

	input := []byte("original")

	value := arena.appendBytes(input)

	copy(input, []byte("modified"))

	if value != "original" {
		t.Fatal("arena retained mutable input")
	}
}

func TestBinaryStringArenaUnicode(t *testing.T) {
	var arena binaryStringArena

	values := []string{
		"日本語",
		"नमस्ते",
		"SearchGO",
		"こんにちは",
		"🚀",
	}

	for _, expected := range values {
		actual := arena.appendBytes([]byte(expected))

		if actual != expected {
			t.Fatal("unicode mismatch")
		}
	}
}

func TestBinaryStringArenaDecoder(t *testing.T) {
	encoder := binaryEncoder{}

	encoder.writeString("SearchGO")
	encoder.writeString("")
	encoder.writeString("binary")

	if encoder.err != nil {
		t.Fatal(encoder.err)
	}

	decoder := binaryDecoder{data: encoder.data}

	var arena binaryStringArena

	if arena.readString(&decoder) != "SearchGO" {
		t.Fatal("first string mismatch")
	}

	if arena.readString(&decoder) != "" {
		t.Fatal("empty string mismatch")
	}

	if arena.readString(&decoder) != "binary" {
		t.Fatal("last string mismatch")
	}

	if err := decoder.finish(); err != nil {
		t.Fatal(err)
	}
}

func TestBinaryStringArenaInvalidDecoder(t *testing.T) {
	decoder := binaryDecoder{
		data: []byte{10, 'a'},
	}

	var arena binaryStringArena

	if arena.readString(&decoder) != "" {
		t.Fatal("expected empty result")
	}

	if decoder.err == nil {
		t.Fatal("expected decoding error")
	}

	if arena.builder.Len() != 0 {
		t.Fatal("invalid data was appended")
	}
}

func TestBinaryStringArenaAllocation(t *testing.T) {
	input := []byte("SearchGO")

	allocations := testing.AllocsPerRun(100, func() {
		var arena binaryStringArena

		arena.grow(len(input) * 1000)

		for i := 0; i < 1000; i++ {
			value := arena.appendBytes(input)

			if value != "SearchGO" {
				panic("string mismatch")
			}
		}
	})

	if allocations > 2 {
		t.Fatalf("too many allocations: %f", allocations)
	}
}

func FuzzBinaryStringArena(f *testing.F) {
	f.Add("compute", "r")
	f.Add("", "")
	f.Add("日本", "語")

	f.Fuzz(func(t *testing.T, prefix, suffix string) {
		var arena binaryStringArena

		first := arena.appendBytes([]byte(prefix))

		second := arena.appendParts(
			first,
			[]byte(suffix),
		)

		arena.appendBytes(
			[]byte(strings.Repeat("x", 1024)),
		)

		if first != prefix {
			t.Fatal("original string changed")
		}

		if second != prefix+suffix {
			t.Fatal("concatenated string mismatch")
		}
	})
}
