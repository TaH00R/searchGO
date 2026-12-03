package document

import (
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFingerprintKnownHash(t *testing.T) {
	hash := Fingerprint("hello")

	result := hex.EncodeToString(hash[:])

	expected := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	if result != expected {
		t.Fatalf("expected %s, got %s", expected, result)
	}
}

func TestFingerprintDeterministic(t *testing.T) {
	content := "Go is a concurrent programming language."

	first := Fingerprint(content)

	for i := 0; i < 1000; i++ {
		if Fingerprint(content) != first {
			t.Fatal("fingerprint is not deterministic")
		}
	}
}

func TestFingerprintEquivalentContent(t *testing.T) {
	tests := []struct {
		name   string
		first  string
		second string
	}{
		{
			"Whitespace",
			"Go is fast",
			"  Go   is fast  ",
		},
		{
			"Newlines",
			"Go is fast",
			"Go\nis\tfast",
		},
		{
			"UnicodeWhitespace",
			"Go is fast",
			"Go\u00a0is\u2003fast",
		},
		{
			"UnicodeNFC",
			"café",
			"cafe\u0301",
		},
		{
			"InvalidUTF8",
			"Go Rust",
			"Go\xffRust",
		},
		{
			"Empty",
			"",
			" \t\n ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := Fingerprint(tt.first)
			second := Fingerprint(tt.second)

			if first != second {
				t.Fatal("equivalent content produced different hashes")
			}
		})
	}
}

func TestFingerprintDifferentContent(t *testing.T) {
	tests := []struct {
		name   string
		first  string
		second string
	}{
		{
			"Case",
			"US",
			"us",
		},
		{
			"Negation",
			"Go is fast",
			"Go is not fast",
		},
		{
			"Punctuation",
			"C++",
			"C#",
		},
		{
			"Numbers",
			"100",
			"1000",
		},
		{
			"WordForms",
			"running",
			"runs",
		},
		{
			"Accents",
			"cafe",
			"café",
		},
		{
			"WordOrder",
			"dog bites man",
			"man bites dog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := Fingerprint(tt.first)
			second := Fingerprint(tt.second)

			if first == second {
				t.Fatal("different content produced identical hashes")
			}
		})
	}
}

func TestFingerprintExtractorIntegration(t *testing.T) {
	extractor := NewExtractor(DefaultConfig())

	first, err := extractor.Extract(RawDocument{
		URL:  "https://example.com/article",
		HTML: []byte("<main><p>Go is fast.</p></main>"),
	})

	if err != nil {
		t.Fatal(err)
	}

	second, err := extractor.Extract(RawDocument{
		URL: "https://example.com/print/article",
		HTML: []byte(`
			<nav>Navigation</nav>
			<article>
				<div><strong>Go</strong> is fast.</div>
			</article>
			<footer>Copyright</footer>
		`),
	})

	if err != nil {
		t.Fatal(err)
	}

	if first.URL == second.URL {
		t.Fatal("expected different URLs")
	}

	if Fingerprint(first.Content) != Fingerprint(second.Content) {
		t.Fatal("identical extracted content produced different hashes")
	}
}

func TestDeduplicatorRegister(t *testing.T) {
	d := NewDeduplicator()

	hash := Fingerprint("Go is fast")

	id, duplicate, err := d.Register(hash, 1)

	if err != nil {
		t.Fatal(err)
	}

	if id != 1 || duplicate {
		t.Fatalf("unexpected registration: %d, %v", id, duplicate)
	}

	if d.Size() != 1 {
		t.Fatalf("unexpected size: %d", d.Size())
	}
}

func TestDeduplicatorDuplicate(t *testing.T) {
	d := NewDeduplicator()

	hash := Fingerprint("Go is fast")

	if _, _, err := d.Register(hash, 1); err != nil {
		t.Fatal(err)
	}

	id, duplicate, err := d.Register(hash, 2)

	if err != nil {
		t.Fatal(err)
	}

	if !duplicate {
		t.Fatal("duplicate was not detected")
	}

	if id != 1 {
		t.Fatalf("unexpected canonical ID: %d", id)
	}

	if d.Size() != 1 {
		t.Fatalf("unexpected size: %d", d.Size())
	}
}

func TestDeduplicatorUniqueDocuments(t *testing.T) {
	d := NewDeduplicator()

	const documents = 1000

	for i := 1; i <= documents; i++ {
		hash := Fingerprint("document " + strconv.Itoa(i))

		id, duplicate, err := d.Register(hash, uint32(i))

		if err != nil {
			t.Fatal(err)
		}

		if duplicate || id != uint32(i) {
			t.Fatalf("unexpected registration for document %d", i)
		}
	}

	if d.Size() != documents {
		t.Fatalf("unexpected size: %d", d.Size())
	}
}

func TestDeduplicatorLookup(t *testing.T) {
	d := NewDeduplicator()

	hash := Fingerprint("search engine")

	if _, exists := d.Lookup(hash); exists {
		t.Fatal("unexpected fingerprint")
	}

	if _, _, err := d.Register(hash, 42); err != nil {
		t.Fatal(err)
	}

	id, exists := d.Lookup(hash)

	if !exists || id != 42 {
		t.Fatalf("unexpected lookup: %d, %v", id, exists)
	}
}

func TestDeduplicatorInvalidID(t *testing.T) {
	d := NewDeduplicator()

	hash := Fingerprint("search engine")

	_, _, err := d.Register(hash, 0)

	if !errors.Is(err, ErrInvalidDocumentID) {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Size() != 0 {
		t.Fatal("invalid document was registered")
	}
}

func TestDeduplicatorConcurrentDuplicate(t *testing.T) {
	d := NewDeduplicator()

	hash := Fingerprint("identical content")

	const workers = 64

	var accepted atomic.Uint32
	var duplicates atomic.Uint32
	var wg sync.WaitGroup

	results := make([]uint32, workers)
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			id, duplicate, err := d.Register(
				hash,
				uint32(index+1),
			)

			if err != nil {
				t.Error(err)
				return
			}

			results[index] = id

			if duplicate {
				duplicates.Add(1)
			} else {
				accepted.Add(1)
			}
		}(i)
	}

	close(start)
	wg.Wait()

	if accepted.Load() != 1 {
		t.Fatalf("expected 1 accepted, got %d", accepted.Load())
	}

	if duplicates.Load() != workers-1 {
		t.Fatalf("unexpected duplicate count: %d", duplicates.Load())
	}

	if d.Size() != 1 {
		t.Fatalf("unexpected size: %d", d.Size())
	}

	canonical, exists := d.Lookup(hash)

	if !exists || canonical == 0 {
		t.Fatal("canonical document not found")
	}

	for _, id := range results {
		if id != canonical {
			t.Fatal("workers received different canonical IDs")
		}
	}
}

func TestDeduplicatorConcurrentUnique(t *testing.T) {
	d := NewDeduplicator()

	const workers = 32
	const iterations = 1000

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(worker int) {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				id := uint32(worker*iterations + j + 1)

				hash := Fingerprint(
					"document " + strconv.FormatUint(uint64(id), 10),
				)

				canonical, duplicate, err := d.Register(hash, id)

				if err != nil {
					t.Error(err)
					return
				}

				if duplicate || canonical != id {
					t.Errorf("unexpected registration for %d", id)
					return
				}

				stored, exists := d.Lookup(hash)

				if !exists || stored != id {
					t.Errorf("unexpected lookup for %d", id)
					return
				}
			}
		}(i)
	}

	wg.Wait()

	expected := workers * iterations

	if d.Size() != expected {
		t.Fatalf("expected %d documents, got %d", expected, d.Size())
	}
}

func BenchmarkFingerprintASCII(b *testing.B) {
	content := strings.Repeat(
		"Go is a concurrent programming language. ",
		1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(content)))

	for b.Loop() {
		Fingerprint(content)
	}
}

func BenchmarkFingerprintUnicode(b *testing.B) {
	content := strings.Repeat(
		"नमस्ते दुनिया café résumé こんにちは ",
		1000,
	)

	b.ReportAllocs()
	b.SetBytes(int64(len(content)))

	for b.Loop() {
		Fingerprint(content)
	}
}

func BenchmarkDeduplicatorRegisterDuplicate(b *testing.B) {
	d := NewDeduplicator()
	hash := Fingerprint("duplicate document")

	d.Register(hash, 1)

	b.ReportAllocs()

	for b.Loop() {
		d.Register(hash, 2)
	}
}

func BenchmarkDeduplicatorLookup(b *testing.B) {
	d := NewDeduplicator()
	hash := Fingerprint("search engine")

	d.Register(hash, 1)

	b.ReportAllocs()

	for b.Loop() {
		d.Lookup(hash)
	}
}

func BenchmarkDeduplicatorParallel(b *testing.B) {
	d := NewDeduplicator()
	hash := Fingerprint("duplicate document")

	d.Register(hash, 1)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			d.Register(hash, 2)
		}
	})
}

func BenchmarkDeduplicatorParallelLookup(b *testing.B) {
	d := NewDeduplicator()
	hash := Fingerprint("search engine")

	d.Register(hash, 1)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			d.Lookup(hash)
		}
	})
}
