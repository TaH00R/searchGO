package persistence

import (
	"os"
	"path/filepath"
	"testing"

	"search-engine/internal/index/indextest"
)

func BenchmarkCorpusFilesystemStorage(b *testing.B) {
	idx, cfg := indextest.LoadCorpus(b)

	for _, format := range []IndexFormat{
		FormatGOB,
		FormatSGIDX,
	} {
		b.Run(string(format), func(b *testing.B) {
			directory := b.TempDir()

			path := filepath.Join(
				directory,
				"corpus."+string(format),
			)

			if err := SaveFile(idx,
				path, cfg, format,
			); err != nil {
				b.Fatal(err)
			}

			info, err := os.Stat(path)
			if err != nil {
				b.Fatal(err)
			}

			size := info.Size()

			b.Run("Load", func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(size)

				for b.Loop() {
					_, _, err := LoadFile(path)

					if err != nil {
						b.Fatal(err)
					}
				}

				b.ReportMetric(
					float64(size)/1048576,
					"index-MiB",
				)
			})

			b.Run("Save", func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(size)

				for b.Loop() {
					err := SaveFile(idx,
						path,
						cfg,
						format,
					)

					if err != nil {
						b.Fatal(err)
					}
				}

				b.ReportMetric(
					float64(size)/1048576,
					"index-MiB",
				)
			})
		})
	}
}
