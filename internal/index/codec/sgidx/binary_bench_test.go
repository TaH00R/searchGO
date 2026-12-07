package sgidx

import (
	"bytes"
	"testing"

	"search-engine/internal/index/codec/gob"
	"search-engine/internal/index/indextest"
)

func BenchmarkCorpusStorageFormats(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	var gobBuffer bytes.Buffer

	if err := gob.Save(idx, &gobBuffer, cfg); err != nil {
		b.Fatal(err)
	}

	gobData := gobBuffer.Bytes()

	binaryData, err := MarshalBinary(idx, cfg)
	if err != nil {
		b.Fatal(err)
	}

	gobDecoded, gobConfig, err := gob.Load(
		bytes.NewReader(gobData),
	)
	if err != nil {
		b.Fatal(err)
	}

	binaryDecoded, binaryConfig, err :=
		UnmarshalBinary(binaryData)

	if err != nil {
		b.Fatal(err)
	}

	indextest.AssertEqual(b, idx, gobDecoded)
	indextest.AssertEqual(b, idx, binaryDecoded)

	if gobConfig != cfg || binaryConfig != cfg {
		b.Fatal("configuration mismatch")
	}

	report := func(b *testing.B, size int) {
		b.ReportMetric(
			float64(size)/1048576,
			"index-MiB",
		)

		b.ReportMetric(
			float64(size)/float64(idx.DocumentCount()),
			"B/document",
		)

		b.ReportMetric(
			float64(idx.DocumentCount())*
				float64(b.N)/b.Elapsed().Seconds(),
			"documents/sec",
		)
	}

	b.Run("GOB/Save", func(b *testing.B) {
		var buffer bytes.Buffer
		buffer.Grow(len(gobData))

		b.ReportAllocs()
		b.SetBytes(int64(len(gobData)))

		for b.Loop() {
			buffer.Reset()

			if err := gob.Save(idx, &buffer, cfg); err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(gobData))
	})

	b.Run("SGIDX/Save", func(b *testing.B) {
		var buffer bytes.Buffer
		buffer.Grow(len(binaryData))

		b.ReportAllocs()
		b.SetBytes(int64(len(binaryData)))

		for b.Loop() {
			buffer.Reset()

			if err := SaveBinary(idx, &buffer, cfg); err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(binaryData))
	})

	b.Run("GOB/Load", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(gobData)))

		var reader bytes.Reader

		for b.Loop() {
			reader.Reset(gobData)

			_, _, err := gob.Load(&reader)
			if err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(gobData))
	})

	b.Run("SGIDX/Load", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(binaryData)))

		var reader bytes.Reader

		for b.Loop() {
			reader.Reset(binaryData)

			_, _, err := LoadBinary(&reader)
			if err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(binaryData))
	})

	b.Run("SGIDX/Marshal", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(binaryData)))

		for b.Loop() {
			_, err := MarshalBinary(idx, cfg)
			if err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(binaryData))
	})

	b.Run("SGIDX/Unmarshal", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(binaryData)))

		for b.Loop() {
			_, _, err := UnmarshalBinary(binaryData)
			if err != nil {
				b.Fatal(err)
			}
		}

		report(b, len(binaryData))
	})
}

func TestCorpusBinaryStorageEquivalence(t *testing.T) {
	idx, cfg := indextest.LoadCorpus(t)

	data, err := MarshalBinary(idx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := UnmarshalBinary(data)
	if err != nil {
		t.Fatal(err)
	}

	indextest.AssertEqual(t, idx, decoded)

	if decodedConfig != cfg {
		t.Fatal("configuration mismatch")
	}

	t.Logf(
		"documents=%d terms=%d size=%d bytes",
		decoded.DocumentCount(),
		decoded.VocabularySize(),
		len(data),
	)
}
