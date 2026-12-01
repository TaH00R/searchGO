package crawler

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type SitemapPolicy struct {
	MaxInputBytes        int64
	MaxDecompressedBytes int64
	MaxEntries           int
	MaxDepth             int
	MaxSitemapsPerOrigin int
}

func DefaultSitemapPolicy() SitemapPolicy {
	return SitemapPolicy{
		MaxInputBytes:        10 * 1024 * 1024,
		MaxDecompressedBytes: 50 * 1024 * 1024,
		MaxEntries:           50000,
		MaxDepth:             3,
		MaxSitemapsPerOrigin: 32,
	}
}

func (p SitemapPolicy) Validate() error {
	if p.MaxInputBytes <= 0 ||
		p.MaxDecompressedBytes <= 0 ||
		p.MaxEntries <= 0 ||
		p.MaxDepth < 0 ||
		p.MaxSitemapsPerOrigin <= 0 {

		return fmt.Errorf("invalid sitemap policy")
	}

	return nil
}

type SitemapKind int

const (
	SitemapUnknown SitemapKind = iota
	SitemapURLSet
	SitemapIndex
)

type Sitemap struct {
	Kind     SitemapKind
	URLs     []string
	Sitemaps []string
}

type sitemapEntry struct {
	Location string `xml:"loc"`
}

func ParseSitemap(
	reader io.Reader,
	policy SitemapPolicy,
) (*Sitemap, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	limited := &io.LimitedReader{
		R: reader,
		N: policy.MaxDecompressedBytes + 1,
	}

	decoder := xml.NewDecoder(limited)

	result := &Sitemap{}

	rootFound := false
	rootClosed := false
	entries := 0

	seen := make(map[string]struct{})

	for {
		token, err := decoder.Token()

		if limited.N == 0 {
			return nil, fmt.Errorf(
				"sitemap exceeds decompressed size limit",
			)
		}

		if err == io.EOF {
			break
		}

		if err != nil {
			return nil, fmt.Errorf(
				"invalid sitemap XML: %w",
				err,
			)
		}

		switch element := token.(type) {

		case xml.StartElement:
			if rootClosed {
				return nil, fmt.Errorf(
					"multiple sitemap root elements",
				)
			}

			if !rootFound {
				rootFound = true

				switch element.Name.Local {
				case "urlset":
					result.Kind = SitemapURLSet

				case "sitemapindex":
					result.Kind = SitemapIndex

				default:
					return nil, fmt.Errorf(
						"unsupported sitemap root: %s",
						element.Name.Local,
					)
				}

				continue
			}

			expected := "url"

			if result.Kind == SitemapIndex {
				expected = "sitemap"
			}

			if element.Name.Local != expected {
				// Ignore optional or unknown elements.
				if err := decoder.Skip(); err != nil {
					return nil, err
				}

				continue
			}

			entries++

			if entries > policy.MaxEntries {
				return nil, fmt.Errorf(
					"sitemap entry limit exceeded",
				)
			}

			var entry sitemapEntry

			if err := decoder.DecodeElement(
				&entry,
				&element,
			); err != nil {
				return nil, err
			}

			location := strings.TrimSpace(
				entry.Location,
			)

			if location == "" {
				continue
			}

			normalized, err := NormalizeURL(location)

			if err != nil {
				continue
			}

			// Avoid retaining duplicate locations.
			if _, exists := seen[normalized]; exists {
				continue
			}

			seen[normalized] = struct{}{}

			if result.Kind == SitemapURLSet {
				result.URLs = append(
					result.URLs,
					normalized,
				)
			} else {
				result.Sitemaps = append(
					result.Sitemaps,
					normalized,
				)
			}

		case xml.EndElement:
			if rootFound {
				rootClosed = true
			}

		case xml.CharData:
			if strings.TrimSpace(string(element)) != "" {
				return nil, fmt.Errorf(
					"unexpected sitemap text",
				)
			}
		}
	}

	if !rootFound || !rootClosed {
		return nil, fmt.Errorf(
			"missing or incomplete sitemap root",
		)
	}

	return result, nil
}

func isGzip(data []byte) bool {
	return len(data) >= 2 &&
		data[0] == 0x1f &&
		data[1] == 0x8b
}

func DecodeSitemap(
	data []byte,
	policy SitemapPolicy,
) (*Sitemap, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	if int64(len(data)) > policy.MaxInputBytes {
		return nil, fmt.Errorf(
			"sitemap exceeds input size limit",
		)
	}

	reader := bytes.NewReader(data)

	if !isGzip(data) {
		return ParseSitemap(reader, policy)
	}

	gzipReader, err := gzip.NewReader(reader)

	if err != nil {
		return nil, fmt.Errorf(
			"invalid gzip sitemap: %w",
			err,
		)
	}

	defer gzipReader.Close()

	return ParseSitemap(gzipReader, policy)
}
