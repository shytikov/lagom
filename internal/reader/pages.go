package reader

import (
	"iter"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/shytikov/lagom/internal/epub"
)

// A textLine is a half-open UTF-8 byte range in its source string.
type textLine struct {
	start int
	end   int
}

type page struct {
	section int
	lines   []textLine
}

type wrappedParagraph struct {
	start int
	text  string
	width int
	lines []textLine
}

const replyWordTarget = 155

func (page page) start() int { return page.lines[0].start }
func (page page) end() int   { return page.lines[len(page.lines)-1].end }

// Pack complete paragraphs onto each page and give oversized paragraphs their own pages.
func paginate(sections []epub.Section, width, height int) []page {
	return paginateWrapped(wrapParagraphs(sections, width), height, nil)
}

func wrapParagraphs(sections []epub.Section, width int) [][]wrappedParagraph {
	wrapped := make([][]wrappedParagraph, len(sections))
	for section, content := range sections {
		offset := 0
		for block := range strings.SplitSeq(content.Text, "\n\n") {
			left := strings.TrimLeftFunc(block, unicode.IsSpace)
			paragraph := strings.TrimRightFunc(left, unicode.IsSpace)
			start := offset + len(block) - len(left)
			offset += len(block) + 2
			if paragraph == "" {
				continue
			}
			wrapped[section] = append(wrapped[section], wrappedParagraph{
				start: start, text: paragraph, width: width, lines: wrapLines(paragraph, width),
			})
		}
	}
	return wrapped
}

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

		for _, paragraph := range paragraphs {
			lines := paragraph.lines
			if len(lines) > height {
				flush()
				for chunk := range splitLongParagraph(paragraph.text, paragraph.width, height) {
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
			current.lines = append(current.lines, offsetLines(slices.Clone(lines), paragraph.start)...)
			if wordCount == nil {
				currentWords += countWords(paragraph.text)
			} else {
				currentWords += wordCount(section, paragraph.start, paragraph.start+len(paragraph.text))
			}
			if currentWords >= replyWordTarget {
				flush()
			}
		}
		flush()
	}
	return pages
}

func offsetLines(lines []textLine, offset int) []textLine {
	for i := range lines {
		lines[i].start += offset
		lines[i].end += offset
	}
	return lines
}

func splitLongParagraph(text string, width, height int) iter.Seq[[]textLine] {
	return func(yield func([]textLine) bool) {
		ends := sentenceEnds(text)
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
				if index >= 0 && ends[index] > start {
					complete := wrapLines(text[start:ends[index]], width)
					if len(complete) <= height {
						lines, end = complete, ends[index]
					}
				}
			}
			if !yield(offsetLines(lines, start)) {
				return
			}
			start = len(text) - len(strings.TrimLeftFunc(text[end:], unicode.IsSpace))
		}
	}
}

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

func wrapLines(text string, width int) []textLine {
	return slices.Collect(wrappedLines(text, width))
}

// Yield lines lazily so pagination can stop at the pane height.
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

func wrappedLineLength(text string, width int) int {
	graphemes := uniseg.NewGraphemes(text)
	columns, end, softBreak := 0, 0, 0
	for graphemes.Next() {
		from, to := graphemes.Positions()
		// A wrapping space belongs to neither rendered line.
		if graphemes.Str() == " " && columns == width {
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
