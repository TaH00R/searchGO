package sgidx

import (
	"encoding/binary"
	"math"
	"testing"

	"search-engine/internal/index"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func TestBinaryUint64EncodedSize(t *testing.T) {
	values := []uint64{
		0,
		1,
		127,
		128,
		16383,
		16384,
		math.MaxUint32,
		math.MaxUint64,
	}

	for _, value := range values {
		encoded := binary.AppendUvarint(nil, value)

		if got := uint64EncodedSize(value); got != len(encoded) {
			t.Fatalf(
				"value=%d expected=%d got=%d",
				value,
				len(encoded),
				got,
			)
		}
	}
}

func TestBinaryStringEncodedSize(t *testing.T) {
	values := []string{
		"",
		"a",
		"SearchGO",
		"日本語",
		"🚀",
		string(make([]byte, 127)),
		string(make([]byte, 128)),
		string(make([]byte, 16384)),
	}

	for _, value := range values {
		size, err := binaryStringEncodedSize(value)
		if err != nil {
			t.Fatal(err)
		}

		encoder := binaryEncoder{}
		encoder.writeString(value)

		if encoder.err != nil {
			t.Fatal(encoder.err)
		}

		if size != uint64(len(encoder.data)) {
			t.Fatal("string size mismatch")
		}
	}
}

func TestBinaryDocumentsEncodedSize(t *testing.T) {
	_, docs := indextest.SampleData()

	size, err := binaryDocumentsEncodedSize(docs)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryDocuments(nil, docs)
	if err != nil {
		t.Fatal(err)
	}

	if size != len(encoded) {
		t.Fatalf("expected %d, got %d", len(encoded), size)
	}
}

func TestBinaryDictionaryEncodedSize(t *testing.T) {
	entries, _, _, err := buildBinaryDictionary(
		indextest.SampleTerms(),
	)

	if err != nil {
		t.Fatal(err)
	}

	size, err := binaryDictionaryEncodedSize(entries)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	if size != len(encoded) {
		t.Fatalf("expected %d, got %d", len(encoded), size)
	}
}

func TestCorpusBinaryEncodedSizes(t *testing.T) {
	idx, _ := indextest.LoadCorpus(t)
	terms, indexDocs := idx.CodecData(snapshot.Access{})

	documentSize, err := binaryDocumentsEncodedSize(indexDocs)
	if err != nil {
		t.Fatal(err)
	}

	documents, err := encodeBinaryDocuments(nil, indexDocs)
	if err != nil {
		t.Fatal(err)
	}

	if documentSize != len(documents) {
		t.Fatal("document section size mismatch")
	}

	entries, _, postingsSize, err :=
		buildBinaryDictionary(terms)

	if err != nil {
		t.Fatal(err)
	}

	dictionarySize, err := binaryDictionaryEncodedSize(entries)
	if err != nil {
		t.Fatal(err)
	}

	dictionary, err := encodeBinaryDictionary(nil, entries)
	if err != nil {
		t.Fatal(err)
	}

	if dictionarySize != len(dictionary) {
		t.Fatal("dictionary section size mismatch")
	}

	t.Logf("document bytes: %d", documentSize)
	t.Logf("dictionary bytes: %d", dictionarySize)
	t.Logf("postings bytes: %d", postingsSize)
}

func FuzzBinaryDocumentEncodedSize(f *testing.F) {
	f.Add("example.com", "SearchGO", uint32(100))
	f.Add("", "", uint32(0))
	f.Add("日本語", "検索", uint32(math.MaxUint32))

	f.Fuzz(func(t *testing.T, url, title string, length uint32) {
		docs := []index.Document{
			{
				URL:    url,
				Title:  title,
				Length: length,
			},
		}

		size, err := binaryDocumentsEncodedSize(docs)
		if err != nil {
			t.Fatal(err)
		}

		encoded, err := encodeBinaryDocuments(nil, docs)
		if err != nil {
			t.Fatal(err)
		}

		if size != len(encoded) {
			t.Fatal("document size mismatch")
		}
	})
}
