package epub

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/client9/htmlterm"
	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html"
)

// documentSection extracts text and heading ranges together, so
// formatting survives reflow.
func documentSection(data []byte) (publication.Section, error) {
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return publication.Section{}, err
	}
	var body textBody
	body.walk(document, false)
	raw := body.text.String()
	lo, hi := trimmedBounds(raw)
	for i := range body.headings {
		body.headings[i].Start -= lo
		body.headings[i].End -= lo
	}
	return publication.Section{Text: raw[lo:hi], Headings: body.headings}, nil
}

// documentStyles renders an XHTML document with htmlterm and maps its ANSI
// formatting back onto the normalized text model used by the reader.
func documentStyles(data []byte, text string, stylesheets []string) ([]publication.StyleSpan, error) {
	source, _ := xmlSource(data)
	decoded, err := io.ReadAll(source)
	if err != nil {
		return nil, fmt.Errorf("decode HTML for formatting: %w", err)
	}
	renderer, err := htmlterm.New(htmlterm.Options{Width: 10000, Stylesheets: stylesheets, NoOSC8Links: true})
	if err != nil {
		return nil, fmt.Errorf("prepare HTML renderer: %w", err)
	}
	rendered, err := renderer.Render(string(decoded))
	if err != nil {
		return nil, fmt.Errorf("render HTML formatting: %w", err)
	}
	return mapRenderedStyles(rendered, text), nil
}

// mapRenderedStyles maps styled output fragments to matching source-text ranges.
func mapRenderedStyles(rendered, text string) []publication.StyleSpan {
	var spans []publication.StyleSpan
	var plain strings.Builder
	style := ""
	searchFrom := 0
	flush := func() {
		value := plain.String()
		plain.Reset()
		if value == "" {
			return
		}
		start := strings.Index(text[searchFrom:], value)
		if start < 0 {
			return
		}
		start += searchFrom
		if style != "" {
			spans = append(spans, publication.StyleSpan{Start: start, End: start + len(value), Open: style})
		}
		searchFrom = start + len(value)
	}
	for i := 0; i < len(rendered); {
		if rendered[i] != '\x1b' || i+1 >= len(rendered) || rendered[i+1] != '[' {
			plain.WriteByte(rendered[i])
			i++
			continue
		}
		flush()
		end := strings.IndexByte(rendered[i+2:], 'm')
		if end < 0 {
			break
		}
		end += i + 2
		sequence := rendered[i : end+1]
		params := rendered[i+2 : end]
		if params == "" || params == "0" {
			style = ""
		} else {
			style += sequence
		}
		i = end + 1
	}
	flush()
	return spans
}

// trimmedBounds returns the subrange of s with surrounding whitespace removed.
func trimmedBounds(s string) (lo, hi int) {
	lo = len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
	hi = max(lo, len(strings.TrimRightFunc(s, unicode.IsSpace)))
	return lo, hi
}

// Pending separators are written when the next visible character arrives.
type textBody struct {
	text     strings.Builder
	headings []publication.Heading
	breaks   int
	space    bool
}

// lineBreak records a pending paragraph break. The maximum pending count
// wins so nested block elements do not stack extra blank lines, and the
// break is only emitted when the next visible character arrives, so
// trailing breaks are dropped. A pending break also clears a pending space.
func (body *textBody) lineBreak(count int) {
	body.breaks = max(body.breaks, count)
	body.space = false
}

// write appends visible text, collapsing runs of whitespace to a single
// space or newline separator and skipping control characters. Nothing is
// written at the very start, so the result never begins with a separator.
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

// walk extracts text from an HTML subtree. Block elements queue pending
// line breaks, headings are recorded with their byte offsets, image alt
// text is kept, and hidden or non-content subtrees are skipped. Nested
// headings are treated as part of the outer heading.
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
		lo, hi := trimmedBounds(body.text.String()[start:end])
		if lo < hi {
			body.headings = append(body.headings, publication.Heading{Start: start + lo, End: start + hi, Level: level})
		}
	}
	if breaks > 0 {
		body.lineBreak(breaks)
	}
	if node.Type == html.ElementNode && (node.Data == "td" || node.Data == "th") {
		body.space = true
	}
}
