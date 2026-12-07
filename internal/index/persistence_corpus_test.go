package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCorpusPersistenceEquivalence(t *testing.T) {
	idx, cfg := loadBenchmarkCorpus(t)

	directory := t.TempDir()

	for _, format := range []IndexFormat{
		FormatGOB,
		FormatSGIDX,
	} {
		t.Run(string(format), func(t *testing.T) {
			path := filepath.Join(
				directory,
				"ag-news."+string(format),
			)

			if err := idx.SaveFile(
				path, cfg, format,
			); err != nil {
				t.Fatal(err)
			}

			decoded, decodedConfig, err :=
				LoadFile(path)

			if err != nil {
				t.Fatal(err)
			}

			if decodedConfig != cfg {
				t.Fatal("configuration mismatch")
			}

			assertBinaryIndexEqual(
				t,
				idx,
				decoded,
			)

			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}

			t.Logf(
				"format=%s documents=%d terms=%d bytes=%d",
				format,
				len(decoded.documents),
				len(decoded.terms),
				info.Size(),
			)
		})
	}
}
