package crawler

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func TestParseSitemapURLSet(t *testing.T) {
	data := `
<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
    <url>
        <loc>https://example.com/a</loc>
    </url>
    <url>
        <loc>https://example.com/b</loc>
        <lastmod>2026-11-20</lastmod>
    </url>
</urlset>`

	result, err := ParseSitemap(
		strings.NewReader(strings.TrimSpace(data)),
		DefaultSitemapPolicy(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Kind != SitemapURLSet {
		t.Fatal("incorrect sitemap type")
	}

	if len(result.URLs) != 2 {
		t.Fatalf(
			"expected 2 URLs, got %d",
			len(result.URLs),
		)
	}

	if result.URLs[0] != "https://example.com/a" ||
		result.URLs[1] != "https://example.com/b" {

		t.Fatalf("incorrect URLs: %v", result.URLs)
	}
}

func TestParseSitemapIndex(t *testing.T) {
	data := `
<sitemapindex>
    <sitemap>
        <loc>https://example.com/articles.xml</loc>
    </sitemap>
    <sitemap>
        <loc>https://example.com/blog.xml.gz</loc>
    </sitemap>
</sitemapindex>`

	result, err := ParseSitemap(
		strings.NewReader(data),
		DefaultSitemapPolicy(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Kind != SitemapIndex {
		t.Fatal("incorrect sitemap type")
	}

	if len(result.Sitemaps) != 2 {
		t.Fatal("incorrect sitemap count")
	}

	if len(result.URLs) != 0 {
		t.Fatal("sitemap index produced document URLs")
	}

	if result.Sitemaps[0] !=
		"https://example.com/articles.xml" ||
		result.Sitemaps[1] !=
			"https://example.com/blog.xml.gz" {

		t.Fatalf(
			"incorrect child sitemaps: %v",
			result.Sitemaps,
		)
	}
}

func TestParseSitemapDeduplication(t *testing.T) {
	data := `
<urlset>
    <url>
        <loc>https://example.com/a</loc>
    </url>
    <url>
        <loc>https://example.com/a</loc>
    </url>
    <url>
        <loc>https://example.com/a?utm_source=test</loc>
    </url>
    <url>
        <loc>not-a-url</loc>
    </url>
    <url>
        <loc>ftp://example.com/file</loc>
    </url>
    <url>
        <loc>https://example.com/b</loc>
    </url>
</urlset>`

	result, err := ParseSitemap(
		strings.NewReader(data),
		DefaultSitemapPolicy(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.URLs) != 2 {
		t.Fatalf(
			"expected 2 unique URLs, got %v",
			result.URLs,
		)
	}
}

func TestParseSitemapInvalidXML(t *testing.T) {
	inputs := []string{
		"",
		"<html></html>",
		"<urlset><url>",
		"<urlset><url></urlset>",
		"<urlset></urlset><urlset></urlset>",
		"unexpected text",
	}

	for _, input := range inputs {
		_, err := ParseSitemap(
			strings.NewReader(input),
			DefaultSitemapPolicy(),
		)

		if err == nil {
			t.Errorf(
				"accepted invalid sitemap: %q",
				input,
			)
		}
	}
}

func TestParseSitemapEntryLimit(t *testing.T) {
	policy := DefaultSitemapPolicy()
	policy.MaxEntries = 2

	data := `
<urlset>
    <url>
        <loc>https://example.com/a</loc>
    </url>
    <url>
        <loc>https://example.com/b</loc>
    </url>
    <url>
        <loc>https://example.com/c</loc>
    </url>
</urlset>`

	_, err := ParseSitemap(
		strings.NewReader(data),
		policy,
	)

	if err == nil {
		t.Fatal("sitemap entry limit was ignored")
	}
}

// compressTestSitemap creates gzip-compressed
// sitemap data for testing.
func compressTestSitemap(
	t *testing.T,
	data string,
) []byte {
	t.Helper()

	var buffer bytes.Buffer

	writer := gzip.NewWriter(&buffer)

	if _, err := writer.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func TestDecodeSitemapGzip(t *testing.T) {
	data := `
<urlset>
    <url>
        <loc>https://example.com/a</loc>
    </url>
</urlset>`

	compressed := compressTestSitemap(t, data)

	result, err := DecodeSitemap(
		compressed,
		DefaultSitemapPolicy(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Kind != SitemapURLSet ||
		len(result.URLs) != 1 ||
		result.URLs[0] != "https://example.com/a" {

		t.Fatal("incorrect gzip sitemap result")
	}
}

func TestDecodeSitemapDecompressionLimit(t *testing.T) {
	policy := DefaultSitemapPolicy()

	policy.MaxDecompressedBytes = 1024

	data := "<urlset>" +
		strings.Repeat(" ", 100000) +
		"</urlset>"

	compressed := compressTestSitemap(t, data)

	_, err := DecodeSitemap(
		compressed,
		policy,
	)

	if err == nil {
		t.Fatal("oversized sitemap was accepted")
	}
}

func TestDecodeSitemapInputLimit(t *testing.T) {
	policy := DefaultSitemapPolicy()
	policy.MaxInputBytes = 16

	data := []byte(
		"<urlset>" +
			strings.Repeat(" ", 100) +
			"</urlset>",
	)

	_, err := DecodeSitemap(data, policy)

	if err == nil {
		t.Fatal("input size limit was ignored")
	}
}
func TestDecodeSitemapCorruptGzip(t *testing.T) {
	data := []byte{
		0x1f, 0x8b, 0x00, 0x01,
	}

	_, err := DecodeSitemap(
		data,
		DefaultSitemapPolicy(),
	)

	if err == nil {
		t.Fatal("corrupted gzip data was accepted")
	}
}
