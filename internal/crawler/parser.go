/*
parser is responsible for parsing HTML content and
extracting relevant information such as the
title, description, text content, and links from the document.
It uses a depth-first search (DFS) traversal of the HTML document tree to gather this information
while skipping irrelevant tags like script, style, and noscript.
The extracted data is returned in a structured format for further processing or indexing.
*/

package crawler

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// represents a parsed document with its title, description, text content, and links
type ParsedDocument struct {
	Title       string
	Description string
	Text        string
	Links       []string
}

// dfs based traversal of the HTML document tree to extract relevant information
func Parse(body []byte) (*ParsedDocument, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	result := &ParsedDocument{}
	var textParts []string

	var traverse func(*html.Node)

	traverse = func(node *html.Node) {
		if node.Type == html.ElementNode {
			// skip script, style, and noscript tags
			switch node.Data {
			case "script", "style", "noscript":
				return

			// extract title
			case "title":
				if node.FirstChild != nil {
					result.Title = node.FirstChild.Data
				}
				return

			// extract meta description
			case "meta":
				var name, content string

				// iterate over the attributes of the meta tag to find name and content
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

			// extract links from anchor tags
			case "a":
				for _, attr := range node.Attr {
					if attr.Key == "href" {
						result.Links = append(
							result.Links,
							attr.Val,
						)
					}
				}
			}
		}

		// extract text content from text nodes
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

	return result, nil
}
