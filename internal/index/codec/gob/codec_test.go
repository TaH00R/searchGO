package gob_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"search-engine/internal/document"
	"search-engine/internal/index/codec/gob"
	"search-engine/internal/index/indextest"
	"search-engine/internal/index/internal/snapshot"
)

func TestIndexSerialization(t *testing.T) {
	idx := indextest.SmallIndex(t)
	cfg := document.DefaultConfig()

	var buffer bytes.Buffer

	if err := gob.Save(idx, &buffer, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, loadedConfig, err := gob.Load(&buffer)

	if err != nil {
		t.Fatal(err)
	}

	if loadedConfig != cfg {
		t.Fatal("configuration changed during serialization")
	}

	terms, documents := idx.CodecData(snapshot.Access{})
	loadedTerms, loadedDocuments := loaded.CodecData(snapshot.Access{})
	if !reflect.DeepEqual(terms, loadedTerms) {
		t.Fatal("posting lists changed during serialization")
	}

	if !reflect.DeepEqual(documents, loadedDocuments) {
		t.Fatal("documents changed during serialization")
	}

	if idx.Statistics() != loaded.Statistics() {
		t.Fatal("statistics changed during serialization")
	}

	query := []string{"go", "fast"}

	if !reflect.DeepEqual(
		idx.SearchAND(query),
		loaded.SearchAND(query),
	) {
		t.Fatal("AND results changed during serialization")
	}

	if !reflect.DeepEqual(
		idx.SearchOR(query),
		loaded.SearchOR(query),
	) {
		t.Fatal("OR results changed during serialization")
	}
}

func TestIndexLoadInvalidData(t *testing.T) {
	_, _, err := gob.Load(
		strings.NewReader("invalid index"),
	)

	if err == nil {
		t.Fatal("invalid index accepted")
	}
}

func BenchmarkCorpusIndexLoad(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		indextest.LoadCorpus(b)
	}
}
