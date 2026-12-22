package epub

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Extract text and heading ranges together so formatting survives reflow.
func documentSection(data []byte) (Section, error) {
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return Section{}, err
	}
	var body textBody
	body.walk(document, false)
	raw := body.text.String()
	left := strings.TrimLeftFunc(raw, unicode.IsSpace)
	removed := len(raw) - len(left)
	for i := range body.headings {
		body.headings[i].Start -= removed
		body.headings[i].End -= removed
	}
	return Section{Text: strings.TrimRightFunc(left, unicode.IsSpace), Headings: body.headings}, nil
}

// Pending separators are written when the next visible character arrives.
type textBody struct {
	text     strings.Builder
	headings []Heading
	breaks   int
	space    bool
}

func (body *textBody) lineBreak(count int) {
	body.breaks = max(body.breaks, count)
	body.space = false
}

func (body *textBody) write(value string) {
	for _, r := range value {
		switch r {
		case ' ', '\n', '\r', '\t', '\f':
			body.space = true
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if body.text.Len() > 0 {
			switch {
			case body.breaks > 0:
				body.text.WriteString(strings.Repeat("\n", body.breaks))
			case body.space:
				body.text.WriteByte(' ')
			}
		}
		body.breaks = 0
		body.space = false
		body.text.WriteRune(r)
	}
}

func (body *textBody) walk(node *html.Node, insideHeading bool) {
	if node.Type == html.TextNode {
		body.write(node.Data)
		return
	}
	var breaks, level int
	if node.Type == html.ElementNode {
		for _, attr := range node.Attr {
			if attr.Key == "hidden" || (attr.Key == "aria-hidden" && attr.Val == "true") {
				return
			}
		}
		switch node.Data {
		case "head", "script", "style", "template", "noscript", "rp", "rt":
			return
		case "br":
			body.lineBreak(1)
			return
		case "img":
			for _, attr := range node.Attr {
				if attr.Key == "alt" {
					body.write(attr.Val)
				}
			}
			return
		case "li", "tr", "dt", "dd":
			breaks = 1
		case "h1", "h2", "h3", "h4", "h5", "h6":
			breaks = 2
			if !insideHeading {
				level = int(node.Data[1] - '0')
			}
		case "p", "div", "section",
			"article", "aside", "blockquote", "figure", "figcaption", "hr", "ol",
			"ul", "dl", "table", "pre", "nav", "footer", "header", "text":
			breaks = 2
		}
		if breaks > 0 {
			body.lineBreak(breaks)
		}
		if node.Data == "li" {
			body.write("• ")
		}
	}
	start := body.text.Len()
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		body.walk(child, insideHeading || level > 0)
	}
	if level > 0 {
		// Exclude separators emitted while entering the heading.
		end := body.text.Len()
		raw := body.text.String()[start:end]
		left := strings.TrimLeftFunc(raw, unicode.IsSpace)
		heading := strings.TrimRightFunc(left, unicode.IsSpace)
		if heading != "" {
			start += len(raw) - len(left)
			body.headings = append(body.headings, Heading{Start: start, End: start + len(heading), Level: level})
		}
	}
	if breaks > 0 {
		body.lineBreak(breaks)
	}
	if node.Type == html.ElementNode && (node.Data == "td" || node.Data == "th") {
		body.space = true
	}
}
