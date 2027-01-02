package epub

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html"
)

// textBody extracts normalized text and tracks the source ranges that style
// annotations need to follow.
type textBody struct {
	// text is a byte slice, not a strings.Builder, so walk can slice the
	// range written by one element without copying the whole chapter.
	text     []byte
	headings []publication.Heading
	styles   []publication.StyleSpan
	quotes   []publication.QuoteSpan
	breaks   int
	space    bool
}

// documentSection extracts text, heading ranges, and semantic formatting so
// those annotations stay aligned when the reader wraps the text differently.
func documentSection(data []byte) (publication.Section, error) {
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return publication.Section{}, err
	}
	var body textBody
	body.walk(document, false)
	raw := string(body.text)
	lo, hi := trimmedBounds(raw)
	for i := range body.headings {
		body.headings[i].Start, body.headings[i].End = shiftedRange(body.headings[i].Start, body.headings[i].End, lo, hi)
	}
	for i := range body.styles {
		body.styles[i].Start, body.styles[i].End = shiftedRange(body.styles[i].Start, body.styles[i].End, lo, hi)
	}
	for i := range body.quotes {
		body.quotes[i].Start, body.quotes[i].End = shiftedRange(body.quotes[i].Start, body.quotes[i].End, lo, hi)
	}
	return publication.Section{Text: raw[lo:hi], Headings: body.headings, Styles: body.styles, Quotes: body.quotes}, nil
}

func shiftedRange(start, end, trimStart, trimEnd int) (int, int) {
	return min(max(0, start-trimStart), trimEnd-trimStart), min(max(0, end-trimStart), trimEnd-trimStart)
}

// trimmedBounds returns the subrange of s with surrounding whitespace removed.
func trimmedBounds(s string) (lo, hi int) {
	lo = len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
	hi = max(lo, len(strings.TrimRightFunc(s, unicode.IsSpace)))
	return lo, hi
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
		if len(body.text) > 0 {
			switch {
			case body.breaks > 0:
				for range body.breaks {
					body.text = append(body.text, '\n')
				}
			case body.space:
				body.text = append(body.text, ' ')
			}
		}
		body.breaks = 0
		body.space = false
		body.text = utf8.AppendRune(body.text, r)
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
	style := publication.None
	if node.Type == html.ElementNode {
		for _, attr := range node.Attr {
			if attr.Key == "hidden" || (attr.Key == "aria-hidden" && attr.Val == "true") {
				return
			}
		}
		style = publication.StyleForElement(node.Data)
		if node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					style |= publication.Underline
					break
				}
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
	start := len(body.text)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		body.walk(child, insideHeading || level > 0)
	}
	if node.Type == html.ElementNode && style != publication.None {
		if lo, hi := body.trimmedRange(start, len(body.text)); lo < hi {
			body.styles = append(body.styles, publication.StyleSpan{Start: lo, End: hi, Kind: style})
		}
	}
	if node.Type == html.ElementNode && node.Data == "blockquote" {
		if lo, hi := body.trimmedRange(start, len(body.text)); lo < hi {
			body.quotes = append(body.quotes, publication.QuoteSpan{Start: lo, End: hi})
		}
	}
	if level > 0 {
		// Exclude separators emitted while entering the heading.
		if lo, hi := body.trimmedRange(start, len(body.text)); lo < hi {
			body.headings = append(body.headings, publication.Heading{Start: lo, End: hi, Level: level})
		}
	}
	if breaks > 0 {
		body.lineBreak(breaks)
	}
	if node.Type == html.ElementNode && (node.Data == "td" || node.Data == "th") {
		body.space = true
	}
}

func (body *textBody) trimmedRange(start, end int) (int, int) {
	lo, hi := trimmedBounds(string(body.text[start:end]))
	return start + lo, start + hi
}
