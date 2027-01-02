package reader

import (
	"iter"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/shytikov/lagom/internal/publication"
)

// A textLine is a half-open UTF-8 byte range in its source string.
type textLine struct {
	start int
	end   int
}

// page is a set of display lines from one section. Lines are offsets
// into the section text, not copied strings, so pages stay cheap to
// rebuild on resize.
type page struct {
	section int
	lines   []textLine
}

// wrappedParagraph is one paragraph wrapped at a fixed width. It is
// cached per width; pages are repacked from these on each resize.
type wrappedParagraph struct {
	start          int
	text           string
	width          int
	lines          []textLine
	sentenceBreaks []int // Computed on first split and reused on height changes.
	chapterStart   bool
}

// pageWordTarget is the word count that ends a page when a paragraph
// boundary reaches it; a single paragraph may exceed it.
const pageWordTarget = 155

const quotePrefix = "│ "

// start and end are the byte offsets of the first and last line's text
// within the page's section.
func (page page) start() int {
	return page.lines[0].start
}

func (page page) end() int {
	return page.lines[len(page.lines)-1].end
}

// paginate reuses paragraph wrapping for a known width and packs pages
// for the current height. Long paragraphs may need wrapping at sentence breaks.
func (m *Model) paginate() []page {
	width := m.responseWidth()
	wrapped, ok := m.wrapped[width]
	if !ok {
		if len(m.wrapped) >= maxCachedWidths && len(m.wrappedOrder) > 0 {
			delete(m.wrapped, m.wrappedOrder[0])
			m.wrappedOrder = m.wrappedOrder[1:]
		}
		wrapped = wrapParagraphs(m.book.Sections, width)
		m.wrapped[width] = wrapped
		m.wrappedOrder = append(m.wrappedOrder, width)
	}
	return paginateWrapped(wrapped, m.responseHeight(), m.wordCountRange)
}

// paginate wraps and packs sections without the per-width wrap cache
// used by Model.paginate; it exists for tests.
func paginate(sections []publication.Section, width, height int) []page {
	return paginateWrapped(wrapParagraphs(sections, width), height, nil)
}

// wrapParagraphs splits each section on blank lines into paragraphs and
// wraps them at width. Offsets are computed against the raw section text
// including the blank lines, so they line up with heading spans.
func wrapParagraphs(sections []publication.Section, width int) [][]wrappedParagraph {
	wrapped := make([][]wrappedParagraph, len(sections))
	for section, content := range sections {
		offset := 0
		headingIndex := 0
		for block := range strings.SplitSeq(content.Text, "\n\n") {
			left := strings.TrimLeftFunc(block, unicode.IsSpace)
			paragraph := strings.TrimRightFunc(left, unicode.IsSpace)
			start := offset + len(block) - len(left)
			// SplitSeq removes the separator, so account for its two bytes to keep
			// paragraph offsets aligned with section headings and saved anchors.
			offset += len(block) + 2
			if paragraph == "" {
				continue
			}
			end := start + len(paragraph)
			for headingIndex < len(content.Headings) && content.Headings[headingIndex].Start < start {
				headingIndex++
			}
			chapterStart := false
			for headingIndex < len(content.Headings) && content.Headings[headingIndex].Start < end {
				if content.Headings[headingIndex].Level == 1 {
					chapterStart = true
				}
				headingIndex++
			}
			lineWidth := width
			if quoteContains(content.Quotes, start, end) {
				lineWidth = max(1, width-indentLength)
			}
			wrapped[section] = append(wrapped[section], wrappedParagraph{
				start: start, text: paragraph, width: lineWidth, lines: wrapLines(paragraph, lineWidth),
				chapterStart: chapterStart,
			})
		}
	}
	return wrapped
}

// paginateWrapped packs wrapped paragraphs into pages of at most height
// lines, flushing when the next paragraph would overflow or the page
// reaches the word target. Paragraphs taller than height are split by
// splitLongParagraph. wordCount may be nil, in which case words are
// counted from the paragraph text directly.
func paginateWrapped(wrapped [][]wrappedParagraph, height int, wordCount func(section, start, end int) int) []page {
	var pages []page
	for section, paragraphs := range wrapped {
		current := page{section: section}
		currentWords := 0
		flush := func() {
			if len(current.lines) > 0 {
				pages = append(pages, current)
				current = page{section: section}
				currentWords = 0
			}
		}

		for i := range paragraphs {
			paragraph := &paragraphs[i]
			if paragraph.chapterStart {
				flush()
			}
			lines := paragraph.lines
			if len(lines) > height {
				flush()
				if paragraph.sentenceBreaks == nil {
					paragraph.sentenceBreaks = sentenceEnds(paragraph.text)
				}
				for chunk := range splitLongParagraph(paragraph.text, paragraph.width, height, paragraph.sentenceBreaks) {
					pages = append(pages, page{section: section, lines: offsetLines(chunk, paragraph.start)})
				}
				continue
			}

			if len(current.lines)+1+len(lines) > height {
				flush()
			}
			if len(current.lines) > 0 {
				blank := current.end()
				current.lines = append(current.lines, textLine{start: blank, end: blank})
			}
			for _, line := range lines {
				current.lines = append(current.lines, textLine{line.start + paragraph.start, line.end + paragraph.start})
			}
			if wordCount == nil {
				currentWords += countWords(paragraph.text)
			} else {
				currentWords += wordCount(section, paragraph.start, paragraph.start+len(paragraph.text))
			}
			if currentWords >= pageWordTarget {
				flush()
			}
		}
		flush()
	}
	return pages
}

// offsetLines shifts every line by offset, mutating the slice. It is
// only called on freshly wrapped lines, so no original offsets survive
// to be protected.
func offsetLines(lines []textLine, offset int) []textLine {
	for i := range lines {
		lines[i].start += offset
		lines[i].end += offset
	}
	return lines
}

// splitLongParagraph yields height-sized chunks of a paragraph that is
// taller than the pane, preferring to end each chunk at the last
// complete sentence that fits. Returned lines are relative to the
// paragraph start.
func splitLongParagraph(text string, width, height int, ends []int) iter.Seq[[]textLine] {
	return func(yield func([]textLine) bool) {
		for start := 0; start < len(text); {
			var lines []textLine
			for line := range wrappedLines(text[start:], width) {
				lines = append(lines, line)
				if len(lines) == height {
					break
				}
			}
			end := start + lines[len(lines)-1].end
			if end < len(text) {
				// Look for the last complete sentence in the available rows.
				index := sort.SearchInts(ends, end+1) - 1
				if index >= 0 && ends[index] > start && ends[index] < end {
					complete := wrapLines(text[start:ends[index]], width)
					if len(complete) <= height {
						lines, end = complete, ends[index]
					}
				}
			}
			if !yield(offsetLines(lines, start)) {
				return
			}
			// Drop the separator whitespace so the next page doesn't start with it.
			start = len(text) - len(strings.TrimLeftFunc(text[end:], unicode.IsSpace))
		}
	}
}

// sentenceEnds returns the byte offsets just after each sentence's last
// non-space character, in order.
func sentenceEnds(text string) []int {
	var ends []int
	for rest, state := text, -1; rest != ""; {
		var sentence string
		sentence, rest, state = uniseg.FirstSentenceInString(rest, state)
		end := len(text) - len(rest)
		ends = append(ends, end-len(sentence)+len(strings.TrimRightFunc(sentence, unicode.IsSpace)))
	}
	return ends
}

// wrapLines wraps text at width and returns every display line.
func wrapLines(text string, width int) []textLine {
	return slices.Collect(wrappedLines(text, width))
}

func wrappedLinesWithQuotes(text string, offset, width int, quotes []publication.QuoteSpan) []textLine {
	var lines []textLine
	position := 0
	for paragraph := range strings.SplitSeq(text, "\n") {
		lineWidth := width
		if quoteContains(quotes, offset+position, offset+position+len(paragraph)) {
			lineWidth = max(1, width-indentLength)
		}
		for line := range wrappedLines(paragraph, lineWidth) {
			lines = append(lines, textLine{start: position + line.start, end: position + line.end})
		}
		position += len(paragraph) + 1
	}
	return lines
}

// wrappedLines yields display lines lazily, so pagination can stop at
// the pane height without wrapping the rest of a paragraph.
func wrappedLines(text string, width int) iter.Seq[textLine] {
	return func(yield func(textLine) bool) {
		offset := 0
		for line := range strings.SplitSeq(text, "\n") {
			if line == "" && !yield(textLine{start: offset, end: offset}) {
				return
			}
			for start := 0; start < len(line); {
				end := start + wrappedLineLength(line[start:], width)
				visible := strings.TrimRight(line[start:end], " ")
				if !yield(textLine{start: offset + start, end: offset + start + len(visible)}) {
					return
				}
				start = end
			}
			offset += len(line) + 1
		}
	}
}

// wrappedLineLength returns the bytes consumed by the next display line.
// It prefers an allowed line break within width and otherwise breaks at
// a grapheme boundary. It always consumes at least one grapheme from
// non-empty text.
func wrappedLineLength(text string, width int) int {
	graphemes := uniseg.NewGraphemes(text)
	columns, end, softBreak := 0, 0, 0
	for graphemes.Next() {
		from, to := graphemes.Positions()
		// A wrapping space belongs to neither rendered line.
		if graphemes.Str() == " " && columns == width {
			// Consume a space at the boundary without showing it on either row.
			return to
		}
		columns += graphemes.Width()
		if columns > width && from > 0 {
			if softBreak > 0 {
				return softBreak
			}
			return end
		}
		end = to
		if graphemes.LineBreak() == uniseg.LineCanBreak {
			softBreak = end
		}
	}
	return end
}
