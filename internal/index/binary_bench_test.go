package index

import (
	"bytes"
	"testing"
)

func BenchmarkCorpusStorageFormats(b *testing.B) {
	idx, cfg := loadBenchmarkCorpus(b)

	var gobBuffer bytes.Buffer

	if err := idx.Save(&gobBuffer, cfg); err != nil {
		b.Fatal(err)
	}

	gobData := gobBuffer.Bytes()

	binaryData, err := idx.MarshalBinary(cfg)
	if err != nil {
		b.Fatal(err)
	}

	gobDecoded, gobConfig, err := Load(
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

	assertBinaryIndexEqual(b, idx, gobDecoded)
	assertBinaryIndexEqual(b, idx, binaryDecoded)

	if gobConfig != cfg || binaryConfig != cfg {
		b.Fatal("configuration mismatch")
	}

	report := func(b *testing.B, size int) {
		b.ReportMetric(
			float64(size)/1048576,
			"index-MiB",
		)

		b.ReportMetric(
			float64(size)/float64(len(idx.documents)),
			"B/document",
		)

		b.ReportMetric(
			float64(len(idx.documents))*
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

			if err := idx.Save(&buffer, cfg); err != nil {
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

			if err := idx.SaveBinary(&buffer, cfg); err != nil {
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

			_, _, err := Load(&reader)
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
			_, err := idx.MarshalBinary(cfg)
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
	idx, cfg := loadBenchmarkCorpus(t)

	data, err := idx.MarshalBinary(cfg)
	if err != nil {
		t.Fatal(err)
	}

	decoded, decodedConfig, err := UnmarshalBinary(data)
	if err != nil {
		t.Fatal(err)
	}

	assertBinaryIndexEqual(t, idx, decoded)

	if decodedConfig != cfg {
		t.Fatal("configuration mismatch")
	}

	t.Logf(
		"documents=%d terms=%d size=%d bytes",
		len(decoded.documents),
		len(decoded.terms),
		len(data),
	)
}
