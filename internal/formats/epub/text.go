package epub

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/client9/htmlterm"
	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html"
)

// textBody extracts normalized text and tracks the source ranges that style
// annotations need to follow.
type textBody struct {
	// text is a byte slice, not a strings.Builder, so walk can slice the
	// range written by one element without copying the whole chapter.
	text      []byte
	headings  []publication.Heading
	textNodes []textRange
	styles    []publication.StyleSpan
	breaks    int
	space     bool
}

type textRange struct {
	start int
	end   int
}

// documentSection extracts text, heading ranges, and semantic formatting so
// those annotations stay aligned when the reader wraps the text differently.
func documentSection(data []byte) (publication.Section, error) {
	section, _, err := documentSectionWithRanges(data)
	return section, err
}

func documentSectionWithRanges(data []byte) (publication.Section, []textRange, error) {
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return publication.Section{}, nil, err
	}
	var body textBody
	body.walk(document, false)
	raw := string(body.text)
	lo, hi := trimmedBounds(raw)
	for i := range body.headings {
		body.headings[i].Start = min(max(0, body.headings[i].Start-lo), hi-lo)
		body.headings[i].End = min(max(0, body.headings[i].End-lo), hi-lo)
	}
	for i := range body.textNodes {
		body.textNodes[i].start = min(max(0, body.textNodes[i].start-lo), hi-lo)
		body.textNodes[i].end = min(max(body.textNodes[i].start, body.textNodes[i].end-lo), hi-lo)
	}
	for i := range body.styles {
		body.styles[i].Start = min(max(0, body.styles[i].Start-lo), hi-lo)
		body.styles[i].End = min(max(0, body.styles[i].End-lo), hi-lo)
	}
	return publication.Section{Text: raw[lo:hi], Headings: body.headings, Styles: body.styles}, body.textNodes, nil
}

// documentStyles renders a text-only skeleton with htmlterm and maps each
// rendered text node's ANSI formatting back onto the normalized text ranges.
// Replacing long prose with IDs avoids asking htmlterm to lay out full chapters.
func documentStyles(data []byte, textNodes []textRange, stylesheets []string) ([]publication.StyleSpan, error) {
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("parse HTML for formatting: %w", err)
	}
	markTextNodes(document, new(int))
	var skeleton strings.Builder
	if err := html.Render(&skeleton, document); err != nil {
		return nil, fmt.Errorf("build HTML formatting skeleton: %w", err)
	}
	renderer, err := htmlterm.New(htmlterm.Options{Width: 10000, Stylesheets: stylesheets, NoOSC8Links: true})
	if err != nil {
		return nil, fmt.Errorf("prepare HTML renderer: %w", err)
	}
	rendered, err := renderer.Render(skeleton.String())
	if err != nil {
		return nil, fmt.Errorf("render HTML formatting: %w", err)
	}
	return mapRenderedMarkerStyles(rendered, textNodes), nil
}

// mapRenderedMarkerStyles uses marker IDs because htmlterm may wrap, transform,
// or hide text; matching rendered words back to the reader's normalized text
// would lose offsets or attach styles to the wrong passage.
func mapRenderedMarkerStyles(rendered string, textNodes []textRange) []publication.StyleSpan {
	var spans []publication.StyleSpan
	// SGR is stateful: keep style changes until htmlterm emits a reset.
	style := ""
	for i := 0; i < len(rendered); {
		if rendered[i] == '\x1b' && i+1 < len(rendered) && rendered[i+1] == '[' {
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
			continue
		}
		if rendered[i] == '[' {
			end := strings.Index(rendered[i:], "]]")
			if end > 2 {
				id, err := strconv.Atoi(rendered[i+2 : i+end])
				if err == nil && id > 0 && id <= len(textNodes) && style != "" {
					rangeAt := textNodes[id-1]
					if rangeAt.start < rangeAt.end {
						if len(spans) > 0 && spans[len(spans)-1].End == rangeAt.start && spans[len(spans)-1].Open == style {
							spans[len(spans)-1].End = rangeAt.end
						} else {
							spans = append(spans, publication.StyleSpan{Start: rangeAt.start, End: rangeAt.end, Open: style})
						}
					}
				}
				i += end + 2
				continue
			}
		}
		i++
	}
	return spans
}

// markTextNodes replaces visible source text with short IDs while retaining
// the element tree and CSS selectors htmlterm needs to compute inherited styles.
func markTextNodes(node *html.Node, nextID *int) {
	if node.Type == html.TextNode {
		if hasVisibleText(node.Data) {
			(*nextID)++
			node.Data = fmt.Sprintf("[[%d]]", *nextID)
		}
		return
	}
	if node.Type == html.ElementNode {
		for _, attr := range node.Attr {
			if attr.Key == "hidden" || (attr.Key == "aria-hidden" && attr.Val == "true") {
				return
			}
		}
		switch node.Data {
		case "head", "script", "style", "template", "noscript", "rp", "rt", "br", "img":
			return
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		markTextNodes(child, nextID)
	}
}

// hasVisibleText matches the control and whitespace filtering in textBody.write.
func hasVisibleText(value string) bool {
	for _, r := range value {
		switch r {
		case ' ', '\n', '\r', '\t', '\f':
			continue
		}
		if !unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// needsCSSFormatting reports whether document CSS adds text styling beyond
// what the reader already gets from semantic HTML tags.
func needsCSSFormatting(data []byte, stylesheets []string) bool {
	classes, tags := cssTextStyleSelectors(stylesheets)
	source, _ := xmlSource(data)
	document, err := html.Parse(source)
	if err != nil {
		return false
	}
	var needs bool
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if needs {
			return
		}
		if node.Type == html.ElementNode {
			for _, attr := range node.Attr {
				if attr.Key == "style" && hasTextStyleDeclaration(attr.Val) && !semanticElement(node.Data) {
					needs = true
					return
				}
				if attr.Key == "class" && !semanticElement(node.Data) {
					for _, class := range strings.Fields(attr.Val) {
						if classes[class] {
							needs = true
							return
						}
					}
				}
			}
			if tags[node.Data] && !semanticElement(node.Data) {
				needs = true
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	return needs
}

// cssTextStyleSelectors is a cheap preflight, not a CSS matcher: if a relevant
// simple selector is present on a non-semantic element, htmlterm does the full
// selector matching. Page-wide body colors stay under the reader's palette.
func cssTextStyleSelectors(stylesheets []string) (map[string]bool, map[string]bool) {
	classes, tags := make(map[string]bool), make(map[string]bool)
	for _, stylesheet := range stylesheets {
		for _, rule := range strings.Split(stylesheet, "}") {
			open := strings.LastIndexByte(rule, '{')
			if open < 0 || !hasTextStyleDeclaration(rule[open+1:]) {
				continue
			}
			for _, selector := range strings.Split(rule[:open], ",") {
				for i := 0; i < len(selector); i++ {
					if selector[i] == '.' {
						start := i + 1
						for i++; i < len(selector) && (selector[i] == '-' || selector[i] == '_' || selector[i] >= 'a' && selector[i] <= 'z' || selector[i] >= 'A' && selector[i] <= 'Z' || selector[i] >= '0' && selector[i] <= '9'); i++ {
						}
						if start < i {
							classes[selector[start:i]] = true
						}
						i--
					}
				}
				trimmed := strings.TrimSpace(selector)
				if trimmed == "" || strings.ContainsAny(trimmed, " #:[*>") {
					continue
				}
				if dot := strings.IndexByte(trimmed, '.'); dot >= 0 {
					trimmed = trimmed[:dot]
				}
				if trimmed != "" && trimmed != "html" && trimmed != "body" {
					tags[strings.ToLower(trimmed)] = true
				}
			}
		}
	}
	return classes, tags
}

// hasTextStyleDeclaration reports whether CSS contains a property that can
// affect ANSI output, ignoring layout-only rules.
func hasTextStyleDeclaration(declarations string) bool {
	declarations = strings.ToLower(declarations)
	for _, property := range []string{"font-style:", "font-weight:", "text-decoration:", "color:", "background-color:"} {
		if strings.Contains(declarations, property) {
			return true
		}
	}
	return false
}

func semanticElement(name string) bool {
	// These elements already get reader-native formatting from their HTML tags,
	// so their ordinary style classes should not trigger a full CSS layout pass.
	switch name {
	case "em", "i", "strong", "b", "u", "a", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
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
		start := len(body.text)
		body.write(node.Data)
		if end := len(body.text); end > start {
			value := string(body.text[start:end])
			// write may emit a pending separator before this node; that separator
			// belongs to the surrounding prose, not to the element's text style.
			start += len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
			body.textNodes = append(body.textNodes, textRange{start: start, end: end})
		}
		return
	}
	var breaks, level int
	style := semanticStyle(node)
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
	start := len(body.text)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		body.walk(child, insideHeading || level > 0)
	}
	if style != "" {
		end := len(body.text)
		lo, hi := trimmedBounds(string(body.text[start:end]))
		if lo < hi {
			body.styles = append(body.styles, publication.StyleSpan{Start: start + lo, End: start + hi, Open: style})
		}
	}
	if level > 0 {
		// Exclude separators emitted while entering the heading.
		end := len(body.text)
		lo, hi := trimmedBounds(string(body.text[start:end]))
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

// semanticStyle returns the terminal style implied by an HTML text element.
func semanticStyle(node *html.Node) string {
	if node.Type != html.ElementNode {
		return ""
	}
	if node.Data == "a" {
		for _, attr := range node.Attr {
			if attr.Key == "href" {
				return "\x1b[4m"
			}
		}
		// ID-only anchors mark fragment destinations and can wrap whole passages.
		return ""
	}
	switch node.Data {
	case "em", "i":
		return "\x1b[3m"
	case "strong", "b":
		return "\x1b[1m"
	case "u":
		return "\x1b[4m"
	default:
		return ""
	}
}
