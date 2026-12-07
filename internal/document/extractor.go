package document

import (
	"bytes"
	"errors"
	"strings"

	"search-engine/internal/document/analysis"

	"golang.org/x/net/html"
)

var (
	ErrEmptyHTML        = errors.New("empty HTML document")
	ErrDocumentTooLarge = errors.New("document exceeds size limit")
	ErrEmptyContent     = errors.New("no searchable content found")
)

type Extractor struct {
	maxDocumentSize int
}

func NewExtractor(cfg Config) *Extractor {
	if cfg.MaxDocumentSize <= 0 {
		cfg.MaxDocumentSize = DefaultConfig().MaxDocumentSize
	}

	return &Extractor{
		maxDocumentSize: cfg.MaxDocumentSize,
	}
}

func (e *Extractor) parse(raw []byte) (*html.Node, error) {
	if len(raw) > e.maxDocumentSize {
		return nil, ErrDocumentTooLarge
	}

	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrEmptyHTML
	}

	return html.Parse(bytes.NewReader(raw))
}

func shouldSkip(tag string) bool {
	switch tag {
	case "script", "style", "noscript",
		"nav", "footer", "iframe",
		"svg", "canvas", "template",
		"form", "button":
		return true
	}

	return false
}

func isBlockElement(tag string) bool {
	switch tag {
	case "address", "article", "aside",
		"blockquote", "br", "dd", "div",
		"dl", "dt", "fieldset", "figcaption",
		"figure", "h1", "h2", "h3", "h4",
		"h5", "h6", "header", "hr",
		"li", "main", "ol", "p", "pre",
		"section", "table", "td", "th",
		"tr", "ul":
		return true
	}

	return false
}

func isHeading(tag string) bool {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}

	return false
}

func getAttribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}

	return ""
}

func isHidden(node *html.Node) bool {
	for _, attr := range node.Attr {
		if attr.Key == "hidden" {
			return true
		}

		if attr.Key == "aria-hidden" &&
			strings.EqualFold(strings.TrimSpace(attr.Val), "true") {
			return true
		}
	}

	return false
}

func extractText(root *html.Node) string {
	var builder strings.Builder

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			if shouldSkip(node.Data) || isHidden(node) {
				return
			}

			if isBlockElement(node.Data) {
				builder.WriteByte(' ')
			}
		}

		if node.Type == html.TextNode {
			builder.WriteString(node.Data)
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}

		if node.Type == html.ElementNode &&
			isBlockElement(node.Data) {
			builder.WriteByte(' ')
		}
	}

	walk(root)

	return analysis.CleanWhitespace(builder.String())
}

func extractMetadata(root *html.Node, doc *Document) {
	var fallbackDescription string

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "html":
				doc.Language = strings.ToLower(
					strings.TrimSpace(getAttribute(node, "lang")),
				)

			case "title":
				if doc.Title == "" {
					doc.Title = extractText(node)
				}

			case "meta":
				name := strings.ToLower(
					getAttribute(node, "name"),
				)

				property := strings.ToLower(
					getAttribute(node, "property"),
				)

				content := analysis.CleanWhitespace(
					getAttribute(node, "content"),
				)

				if name == "description" && doc.Description == "" {
					doc.Description = content
				}

				if property == "og:description" &&
					fallbackDescription == "" {
					fallbackDescription = content
				}

			case "body":
				return
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(root)

	if doc.Description == "" {
		doc.Description = fallbackDescription
	}
}

func findContentRoot(root *html.Node) (*html.Node, string) {
	var mainNode *html.Node
	var articleNode *html.Node
	var bodyNode *html.Node

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			if shouldSkip(node.Data) || isHidden(node) {
				return
			}

			switch node.Data {
			case "main":
				if mainNode == nil {
					mainNode = node
				}

			case "article":
				if articleNode == nil {
					articleNode = node
				}

			case "body":
				if bodyNode == nil {
					bodyNode = node
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(root)

	for _, candidate := range []*html.Node{
		mainNode, articleNode, bodyNode,
	} {
		if candidate != nil {
			if text := extractText(candidate); text != "" {
				return candidate, text
			}
		}
	}

	if bodyNode != nil {
		return bodyNode, ""
	}

	return root, extractText(root)
}

func extractHeadings(root *html.Node) []string {
	var headings []string

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			if shouldSkip(node.Data) || isHidden(node) {
				return
			}

			if isHeading(node.Data) {
				text := extractText(node)

				if text != "" {
					headings = append(headings, text)
				}

				return
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(root)

	return headings
}

func (e *Extractor) Extract(raw RawDocument) (Document, error) {
	root, err := e.parse(raw.HTML)

	if err != nil {
		return Document{}, err
	}

	return e.ExtractNode(root, raw.URL)
}

func (e *Extractor) ExtractNode(
	root *html.Node,
	url string,
) (Document, error) {
	if root == nil {
		return Document{}, ErrEmptyHTML
	}

	doc := Document{
		URL: url,
	}

	extractMetadata(root, &doc)

	contentRoot, content := findContentRoot(root)

	doc.Content = content
	doc.Headings = extractHeadings(contentRoot)

	if doc.Content == "" {
		return Document{}, ErrEmptyContent
	}

	if doc.Title == "" && len(doc.Headings) > 0 {
		doc.Title = doc.Headings[0]
	}

	return doc, nil
}
