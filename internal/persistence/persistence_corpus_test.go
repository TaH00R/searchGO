package persistence

import (
	"os"
	"path/filepath"
	"testing"

	"search-engine/internal/index/indextest"
)

func TestCorpusPersistenceEquivalence(t *testing.T) {
	idx, cfg := indextest.LoadCorpus(t)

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

			if err := SaveFile(idx,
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

			indextest.AssertEqual(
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
				decoded.DocumentCount(),
				decoded.VocabularySize(),
				info.Size(),
			)
		})
	}
}
