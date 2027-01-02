package reader

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/publication"
)

// readingTurn holds the passage archived when leaving a page, plus its
// elapsed time and chapter and book ETAs. Its text is sliced from a section,
// so start and headings share the section's byte offsets.
type readingTurn struct {
	startedAt       time.Time
	text            string
	start           int // The offset of text in its section, shared with the heading spans.
	section         int
	headings        []publication.Heading
	styles          []publication.StyleSpan
	quotes          []publication.QuoteSpan
	elapsed         time.Duration
	finishChapterIn time.Duration
	finishBookIn    time.Duration
	firstRow        int // First text row in historyLines, or -1 for an empty turn.
	rowStarts       []int
}

// end returns the exclusive section offset after this turn's text.
func (turn readingTurn) end() int {
	return turn.start + len(turn.text)
}

// visibleSpan returns the union of the text seen in this turn and the
// text revealed so far, so a resize cannot lose text that scrolled off.
func (m Model) visibleSpan() textLine {
	if m.current < 0 || m.current >= len(m.pages) {
		return textLine{}
	}
	current := m.pages[m.current]
	return textLine{start: min(m.seen.start, current.start()), end: max(m.seen.end, m.revealed)}
}

// currentTurn snapshots the revealed passage, including text that was
// visible before a resize.
func (m Model) currentTurn() readingTurn {
	if m.current < 0 || m.current >= len(m.pages) || len(m.book.Sections) == 0 {
		return readingTurn{startedAt: m.turnAt}
	}
	span := m.visibleSpan()
	section := m.book.Sections[m.pages[m.current].section]
	return readingTurn{
		startedAt: m.turnAt, text: section.Text[span.start:span.end],
		start: span.start, section: m.pages[m.current].section,
		headings: section.Headings, styles: section.Styles, quotes: section.Quotes,
	}
}

// layoutHistory rebuilds all archived text at the current width.
// Reflowing is O(history), so it runs on resize, not on scroll or render.
func (m *Model) layoutHistory() {
	m.historyLines = m.openingRows()
	for i := range m.history {
		m.archiveTurnRows(&m.history[i])
	}
}

// archiveTurnRows appends the turn and records where its text starts.
func (m *Model) archiveTurnRows(turn *readingTurn) {
	m.appendArchivedTurn(turn)
	m.appendTurnETA(turn)
}

// reviewAdjacentPage scrolls to the most recent archived copy of the
// target page. Going back beyond the transcript starts a new one.
func (m *Model) reviewAdjacentPage(delta int) tea.Cmd {
	target := m.current + delta
	if target < 0 || target >= len(m.pages) {
		return nil
	}
	page := m.pages[target]
	start, end := page.start(), page.end()
	for i := len(m.history) - 1; i >= 0; i-- {
		turn := m.history[i]
		if turn.firstRow >= 0 && turn.section == page.section &&
			turn.start <= start && turn.end() >= end {
			m.historyTop = turn.firstRow
			return nil
		}
	}
	if delta < 0 {
		return m.rewindTranscript(target)
	}
	return m.stagePage(delta)
}

// reviewEarlierTurn moves to the previous archived turn, or rewinds the
// book when the viewport is at the oldest turn in the transcript.
func (m *Model) reviewEarlierTurn() tea.Cmd {
	oldest := -1
	for i := len(m.history) - 1; i >= 0; i-- {
		row := m.history[i].firstRow
		if row < 0 {
			continue
		}
		if row < m.historyTop {
			m.historyTop = row
			return nil
		}
		oldest = i
	}
	if oldest < 0 {
		return m.reviewAdjacentPage(-1)
	}

	turn := m.history[oldest]
	target := m.pageContaining(turn.section, turn.start)
	// Reflow can put the start of the archived turn inside an earlier page.
	if m.pages[target].start() == turn.start {
		target--
	}
	return m.rewindTranscript(target)
}

// reviewLaterTurn snaps to the next archived turn or returns to the live page.
func (m *Model) reviewLaterTurn() {
	for _, turn := range m.history {
		if turn.firstRow > m.historyTop {
			m.historyTop = turn.firstRow
			return
		}
	}
	m.historyTop = -1
}

// historyWindow returns the first visible row and the end of line scrolling.
// A turn jump can pin its first row to the top of the viewport even when
// the remaining transcript does not fill the screen.
func (m Model) historyWindow(total int) (start, bottom int) {
	bottom = max(0, total-m.transcriptHeight())
	if m.streamTopValid {
		bottom = max(bottom, min(m.streamTop, max(0, total-1)))
	}
	if m.historyTop < 0 {
		return bottom, bottom
	}
	return min(m.historyTop, max(0, total-1)), bottom
}

// scrollHistory moves the history viewport by delta rows, clamping to
// the legal range. Reaching the bottom resumes following the live turn
// (historyTop becomes -1).
func (m *Model) scrollHistory(delta int) {
	if !m.fits() {
		return
	}
	live := m.liveTurnRows()
	start, bottom := m.historyWindow(len(m.historyLines) + len(live))
	next := max(0, start+delta)
	// An upward gesture enters review mode when history exists, even if it
	// currently fits on screen; wheel down returns to following the live turn.
	if next < bottom || (delta < 0 && (m.historyTop >= 0 || len(m.history) > 0)) {
		m.historyTop = next
	} else {
		m.historyTop = -1
	}
}

// historyKey handles transcript navigation and rewinding. Esc returns to
// the live turn.
func (m *Model) historyKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.Code {
	case tea.KeyEscape:
		m.historyTop = -1
	case tea.KeyUp, tea.KeyLeft, tea.KeyPgUp, tea.KeyBackspace:
		return m.reviewEarlierTurn()
	case tea.KeyDown, tea.KeyRight, tea.KeyPgDown, tea.KeySpace:
		m.reviewLaterTurn()
	case tea.KeyEnter:
		m.scrollHistory(m.transcriptHeight())
	default:
		switch msg.Text {
		case "h", "k":
			return m.reviewEarlierTurn()
		case "j", "l":
			m.reviewLaterTurn()
		}
	}
	return nil
}
