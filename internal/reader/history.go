package reader

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/epub"
)

// readingTurn holds the passage archived when leaving a page, plus its
// elapsed time and book ETA. Its text is sliced from a section, so start
// and headings share the section's byte offsets.
type readingTurn struct {
	startedAt time.Time
	text      string
	start     int // The offset of text in its section, shared with the heading spans.
	section   int
	headings  []epub.Heading
	elapsed   time.Duration
	finishIn  time.Duration
	firstRow  int // First text row in historyLines, or -1 for an empty turn.
}

// visibleSpan returns the union of the text seen in this turn and the
// text revealed so far, so a resize cannot lose text that scrolled off.
func (r Model) visibleSpan() textLine {
	if r.current < 0 || r.current >= len(r.pages) {
		return textLine{}
	}
	current := r.pages[r.current]
	return textLine{start: min(r.seen.start, current.start()), end: max(r.seen.end, r.revealed)}
}

// currentTurn snapshots the revealed passage, including text that was
// visible before a resize.
func (r Model) currentTurn() readingTurn {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return readingTurn{startedAt: r.turnAt}
	}
	span := r.visibleSpan()
	section := r.book.Sections[r.pages[r.current].section]
	return readingTurn{
		startedAt: r.turnAt, text: section.Text[span.start:span.end],
		start: span.start, section: r.pages[r.current].section, headings: section.Headings,
	}
}

// layoutHistory rebuilds all archived text at the current width.
// Reflowing is O(history), so it runs on resize, not on scroll or render.
func (r *Model) layoutHistory() {
	r.historyLines = r.openingRows()
	for i := range r.history {
		r.archiveTurnRows(&r.history[i])
	}
}

// archiveTurnRows appends the turn and records where its text starts.
func (r *Model) archiveTurnRows(turn *readingTurn) {
	width := r.frameWidth()
	r.historyLines = appendArchivedTurn(r.historyLines, turn, width)
	r.historyLines = appendTurnETA(r.historyLines, *turn, width)
}

// reviewAdjacentPage scrolls to the most recent archived copy of the
// target page. Going back beyond the transcript starts a new one.
func (r *Model) reviewAdjacentPage(delta int) tea.Cmd {
	target := r.current + delta
	if target < 0 || target >= len(r.pages) {
		return nil
	}
	page := r.pages[target]
	start, end := page.start(), page.end()
	for i := len(r.history) - 1; i >= 0; i-- {
		turn := r.history[i]
		if turn.firstRow >= 0 && turn.section == page.section &&
			turn.start <= start && turn.start+len(turn.text) >= end {
			r.historyTop = turn.firstRow
			return nil
		}
	}
	if delta < 0 {
		return r.rewindTranscript(target)
	}
	return r.stagePage(delta)
}

// reviewEarlierTurn moves to the previous archived turn, or rewinds the
// book when the viewport is at the oldest turn in the transcript.
func (r *Model) reviewEarlierTurn() tea.Cmd {
	oldest := -1
	for i := len(r.history) - 1; i >= 0; i-- {
		row := r.history[i].firstRow
		if row < 0 {
			continue
		}
		if row < r.historyTop {
			r.historyTop = row
			return nil
		}
		oldest = i
	}
	if oldest < 0 {
		return r.reviewAdjacentPage(-1)
	}

	turn := r.history[oldest]
	target := r.pageContaining(turn.section, turn.start)
	// Reflow can put the start of the archived turn inside an earlier page.
	if r.pages[target].start() == turn.start {
		target--
	}
	return r.rewindTranscript(target)
}

// reviewLaterTurn snaps to the next archived turn or returns to the live page.
func (r *Model) reviewLaterTurn() {
	for _, turn := range r.history {
		if turn.firstRow > r.historyTop {
			r.historyTop = turn.firstRow
			return
		}
	}
	r.historyTop = -1
}

// historyWindow returns the first visible row and the end of line scrolling.
// A turn jump can pin its first row to the top of the viewport even when
// the remaining transcript does not fill the screen.
func (r Model) historyWindow(total int) (start, bottom int) {
	bottom = max(0, total-r.transcriptHeight())
	if r.streamTopValid {
		bottom = max(bottom, min(r.streamTop, max(0, total-1)))
	}
	if r.historyTop < 0 {
		return bottom, bottom
	}
	return min(r.historyTop, max(0, total-1)), bottom
}

// scrollHistory moves the history viewport by delta rows, clamping to
// the legal range. Reaching the bottom resumes following the live turn
// (historyTop becomes -1).
func (r *Model) scrollHistory(delta int) {
	if !r.fits() {
		return
	}
	live := r.liveTurnRows()
	start, bottom := r.historyWindow(len(r.historyLines) + len(live))
	next := max(0, start+delta)
	if next < bottom || (delta < 0 && r.historyTop >= 0) {
		r.historyTop = next
	} else {
		r.historyTop = -1
	}
}

// historyKey handles transcript navigation and rewinding. Esc, End,
// or G returns to the live turn.
func (r *Model) historyKey(msg tea.KeyPressMsg) tea.Cmd {
	if delta, ok := halfPageScroll(msg, r.transcriptHeight()); ok {
		r.scrollHistory(delta)
		return nil
	}
	if top, ok := historyJump(msg); ok {
		r.historyTop = top
		return nil
	}
	switch msg.Code {
	case tea.KeyEscape, tea.KeyEnd:
		r.historyTop = -1
	case tea.KeyUp, tea.KeyLeft:
		return r.reviewEarlierTurn()
	case tea.KeyDown, tea.KeyRight:
		r.reviewLaterTurn()
	case tea.KeySpace:
		r.scrollHistory(1)
	case tea.KeyPgUp:
		r.scrollHistory(-r.transcriptHeight())
	case tea.KeyPgDown, tea.KeyEnter:
		r.scrollHistory(r.transcriptHeight())
	case tea.KeyHome:
		r.historyTop = 0
	default:
		switch msg.Text {
		case "j":
			r.scrollHistory(1)
		case "k":
			r.scrollHistory(-1)
		}
	}
	return nil
}
