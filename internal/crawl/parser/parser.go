package parser

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

type ParsedDocument struct {
	Title       string
	Description string
	Text        string
	Links       []string
}

func ParseDOM(body []byte) (*html.Node, error) {
	return html.Parse(bytes.NewReader(body))
}

func ExtractLinks(root *html.Node) []string {
	var links []string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script", "style", "noscript":
				return
			case "a":
				for _, attr := range node.Attr {
					if attr.Key == "href" {
						links = append(links, attr.Val)
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	if root != nil {
		walk(root)
	}
	return links
}

func Parse(body []byte) (*ParsedDocument, error) {
	doc, err := ParseDOM(body)
	if err != nil {
		return nil, err
	}

	result := &ParsedDocument{}
	var textParts []string

	var traverse func(*html.Node)

	traverse = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script", "style", "noscript":
				return

			case "title":
				if node.FirstChild != nil {
					result.Title = node.FirstChild.Data
				}
				return

			case "meta":
				var name, content string

				for _, attr := range node.Attr {
					switch attr.Key {
					case "name":
						name = attr.Val
					case "content":
						content = attr.Val
					}
				}

				if strings.EqualFold(name, "description") {
					result.Description = content
				}

			}
		}

		if node.Type == html.TextNode {
			text := strings.TrimSpace(node.Data)

			if text != "" {
				textParts = append(textParts, text)
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			traverse(child)
		}
	}

	traverse(doc)

	result.Text = strings.Join(textParts, " ")
	result.Links = ExtractLinks(doc)

	return result, nil
}
