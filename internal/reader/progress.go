package reader

import (
	"sort"
	"strings"
	"time"
)

// progressBar shows progress at the given percentage, using the frame width
// and palette from the model.
func (m Model) progressBar(percent int) string {
	width := m.frameWidth()
	if width <= 0 {
		return ""
	}
	position := progressMarkerPosition(width, percent)
	bar := []rune(strings.Repeat("─", width))
	if width > 1 {
		bar[0] = '╶'
		bar[width-1] = '╴'
	}
	bar[position] = progressMarkerRune(position, width, '┌', '┐')
	return m.palette().accent.Render(string(bar))
}

func progressMarkerRune(position, width int, left, right rune) rune {
	if position == 0 {
		return left
	}
	if position == width-1 {
		return right
	}
	return '┬'
}

func progressMarkerPosition(width, percent int) int {
	return min(width-1, max(0, percent*width/100))
}

func speedProgressJunction(width, percent int) string {
	if progressMarkerPosition(width, percent) == width-1 {
		return "┤"
	}
	return "┘"
}

// pageContaining finds the last page in section starting at or before
// anchor, or that section's first page when anchor precedes it. A section
// with no pages can yield a neighboring section's page.
func (m Model) pageContaining(section, anchor int) int {
	next := sort.Search(len(m.pages), func(i int) bool {
		candidate := m.pages[i]
		return candidate.section > section ||
			(candidate.section == section && candidate.start() > anchor)
	})
	if next < len(m.pages) && m.pages[next].section == section &&
		(next == 0 || m.pages[next-1].section != section) {
		return next
	}
	return max(0, next-1)
}

// currentSection returns the section index of the current page, or
// false before pagination or when the page's section is out of range.
func (m Model) currentSection() (int, bool) {
	if m.current < 0 || m.current >= len(m.pages) || len(m.book.Sections) == 0 {
		return 0, false
	}
	section := m.pages[m.current].section
	if section < 0 || section >= len(m.book.Sections) {
		return 0, false
	}
	return section, true
}

// percentOf converts a read/total byte count to a whole percentage,
// returning 0 when nothing has been read or the total is empty.
func percentOf(read, total int) int {
	if read <= 0 || total <= 0 {
		return 0
	}
	return int(int64(read) * 100 / int64(total))
}

// projectedChapterFinish estimates the time left in the current section
// from the cumulative reading pace and the end of the completed turn.
func (m Model) projectedChapterFinish(turn readingTurn) time.Duration {
	wpm := m.pace.wordsPerMinute()
	if wpm == 0 || turn.section < 0 || turn.section >= len(m.book.Sections) {
		return 0
	}
	section := m.book.Sections[turn.section].Text
	read := m.wordCountAt(turn.section, min(len(section), turn.end()))
	remaining := m.wordCountAt(turn.section, len(section)) - read
	return time.Duration(float64(time.Minute) * float64(remaining) / float64(wpm))
}

// projectedFinish estimates the time left in the book from the cumulative
// reading pace and the end of the completed turn.
func (m Model) projectedFinish(turn readingTurn) time.Duration {
	wpm := m.pace.wordsPerMinute()
	if wpm == 0 || turn.section < 0 || turn.section >= len(m.book.Sections) {
		return 0
	}
	section := m.book.Sections[turn.section].Text
	end := min(len(section), turn.end())
	read := m.sectionWords[turn.section] + m.wordCountAt(turn.section, end)
	remaining := m.sectionWords[len(m.book.Sections)] - read
	return time.Duration(float64(time.Minute) * float64(remaining) / float64(wpm))
}

// wordCountAt counts words whose end offset is at or before end.
func (m Model) wordCountAt(section, end int) int {
	ends := m.wordEnds[section]
	return sort.Search(len(ends), func(i int) bool { return ends[i] > end })
}

// resetSeen starts the seen span at the first line of the current page.
func (m *Model) resetSeen() {
	start := m.pages[m.current].start()
	m.seen = textLine{start: start, end: start}
}

// wordCountRange counts words with end offsets in (start, end].
func (m Model) wordCountRange(section, start, end int) int {
	return m.wordCountAt(section, end) - m.wordCountAt(section, start)
}

// chapterPercent is the percentage of the current section (chapter)
// revealed so far. It returns 0 before pagination.
func (m Model) chapterPercent() int {
	section, anchor, ok := m.progressPosition()
	if !ok {
		return 0
	}
	return percentOf(anchor, len(m.book.Sections[section].Text))
}

// readingPercent uses the book-wide normalized-text byte offset, the same
// coordinate system as saved anchors, so resize and reflow do not move it.
func (m Model) readingPercent() int {
	section, anchor, ok := m.progressPosition()
	if !ok {
		return 0
	}
	return percentOf(m.sectionStarts[section]+anchor, m.sectionStarts[len(m.book.Sections)])
}

// progressPosition follows the reviewed transcript position when browsing
// history, and the visible end of the live page otherwise.
func (m Model) progressPosition() (section, anchor int, ok bool) {
	if m.historyTop >= 0 && m.historyTop < len(m.historyLines) {
		selected := -1
		for i, turn := range m.history {
			if turn.firstRow < 0 || turn.text == "" {
				continue
			}
			if selected < 0 || turn.firstRow <= m.historyTop {
				selected = i
			}
			if turn.firstRow > m.historyTop {
				break
			}
		}
		if selected >= 0 {
			turn := m.history[selected]
			return turn.section, turn.end(), true
		}
	}
	section, ok = m.currentSection()
	if !ok {
		return 0, 0, false
	}
	return section, m.visibleSpan().end, true
}
