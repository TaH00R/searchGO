package document

import (
	"golang.org/x/net/html"
	"strconv"
	"strings"
	"testing"
)

func generateBenchmarkHTML(paragraphs int) string {
	var builder strings.Builder
	builder.WriteString(`
		<html lang="en">
			<head>
				<title>Search Engine Benchmark</title>
				<meta name="description" content="Document processing benchmark">
			</head>
			<body>
				<nav>Home About Contact</nav>
				<main>
					<h1>Search Engine Architecture</h1>
	`)
	for i := 0; i < paragraphs; i++ {
		builder.WriteString("<p>Document section ")
		builder.WriteString(strconv.Itoa(i))
		builder.WriteString(". Search engines are processing documents concurrently. The crawler discovers pages and retrieves information. Tokenization and normalization improve searching performance. Go provides efficient concurrency and memory management.</p>")
	}
	builder.WriteString(`
				</main>
				<footer>Copyright 2026</footer>
			</body>
		</html>
	`)
	return builder.String()
}
func benchmarkConfigurations() []struct {
	name                string
	stopWords, stemming bool
} {
	return []struct {
		name                string
		stopWords, stemming bool
	}{{"Default", false, false}, {"Full", true, true}}
}
func BenchmarkProcessor(b *testing.B) {
	for _, size := range []struct {
		name       string
		paragraphs int
	}{{"Small", 5}, {"Medium", 25}, {"Large", 200}} {
		raw := RawDocument{URL: "https://example.com", HTML: []byte(generateBenchmarkHTML(size.paragraphs))}
		for _, c := range benchmarkConfigurations() {
			b.Run(size.name+"/"+c.name, func(b *testing.B) {
				cfg := DefaultConfig()
				cfg.RemoveStopWords = c.stopWords
				cfg.EnableStemming = c.stemming
				p := NewProcessor(cfg)
				b.ReportAllocs()
				b.SetBytes(int64(len(raw.HTML)))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := p.Process(raw); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "docs/sec")
			})
		}
	}
}
func BenchmarkProcessorParallel(b *testing.B) {
	raw := RawDocument{URL: "https://example.com", HTML: []byte(generateBenchmarkHTML(25))}
	for _, c := range benchmarkConfigurations() {
		b.Run(c.name, func(b *testing.B) {
			cfg := DefaultConfig()
			cfg.RemoveStopWords = c.stopWords
			cfg.EnableStemming = c.stemming
			p := NewProcessor(cfg)
			b.ReportAllocs()
			b.SetBytes(int64(len(raw.HTML)))
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := p.Process(raw); err != nil {
						b.Error(err)
						return
					}
				}
			})
			b.StopTimer()
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "docs/sec")
		})
	}
}
func BenchmarkProcessorExistingDocument(b *testing.B) {
	doc, err := NewExtractor(DefaultConfig()).Extract(RawDocument{URL: "https://example.com", HTML: []byte(generateBenchmarkHTML(25))})
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range benchmarkConfigurations() {
		b.Run(c.name, func(b *testing.B) {
			cfg := DefaultConfig()
			cfg.RemoveStopWords = c.stopWords
			cfg.EnableStemming = c.stemming
			p := NewProcessor(cfg)
			b.ReportAllocs()
			b.SetBytes(int64(len(doc.Content)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := p.ProcessDocument(doc); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "docs/sec")
		})
	}
}
func BenchmarkProcessorCorpus50K(b *testing.B) {
	const documents = 50000
	p := NewProcessor(DefaultConfig())
	corpus := make([]Document, documents)
	var totalBytes int64
	base := strings.Repeat("Search engines process documents and retrieve information. ", 20)
	for i := range corpus {
		id := strconv.Itoa(i + 1)
		corpus[i] = Document{ID: uint32(i + 1), URL: "https://example.com/document/" + id, Title: "Document " + id, Content: base + "Unique document number " + id, Language: "en"}
		totalBytes += int64(len(corpus[i].Content))
	}
	b.ReportAllocs()
	b.SetBytes(totalBytes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, doc := range corpus {
			if _, err := p.ProcessDocument(doc); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.StopTimer()
	seconds := b.Elapsed().Seconds()
	b.ReportMetric(float64(b.N)*documents/seconds, "docs/sec")
	b.ReportMetric(seconds/float64(b.N)*1000, "ms/corpus")
	b.ReportMetric(documents, "docs/op")
}
func BenchmarkProcessorNodeMetadata(b *testing.B) {
	root, err := html.Parse(strings.NewReader(generateBenchmarkHTML(25)))
	if err != nil {
		b.Fatal(err)
	}
	p := NewProcessor(DefaultConfig())
	for _, mode := range []string{"FullAnalysis", "MetadataOnly"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if mode == "MetadataOnly" {
					_, err := p.ProcessNodeMetadata(root, "https://example.com")
					if err != nil {
						b.Fatal(err)
					}
				} else {
					_, err := p.ProcessNode(root, "https://example.com")
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
func BenchmarkStemmerVocabulary(b *testing.B) {
	cfg := DefaultConfig()
	cfg.EnableStemming = true
	s := NewStemmer(cfg)
	for _, n := range []int{32, 256, 4096} {
		tokens := make([]string, 4096)
		for i := range tokens {
			v := i % n
			tokens[i] = "searching" + string(rune('a'+v%26)) + string(rune('a'+v/26%26)) + string(rune('a'+v/676%26))
		}
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s.StemTokens(tokens)
			}
		})
	}
}
