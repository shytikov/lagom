package reader

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/epub"
)

// readingTurn is one archived page: the text as shown when the reader
// moved on, plus the pace and progress snapshot taken at that moment.
// text is a slice of its section's text, so start and headings align
// with section offsets.
type readingTurn struct {
	startedAt   time.Time
	text        string
	start       int // The offset of text in its section, shared with the heading spans.
	section     int
	headings    []epub.Heading
	words       int
	readPercent int
	elapsed     time.Duration
	finishIn    time.Duration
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

// currentTurn snapshots the text currently visible for the page being
// left, using the union of the previously seen span and the revealed
// offset so a resize does not lose text that scrolled off.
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
	for _, turn := range r.history {
		r.historyLines = r.archiveTurnRows(r.historyLines, turn)
	}
}

// archiveTurnRows appends a turn's text and stats at the current frame width.
func (r Model) archiveTurnRows(rows []string, turn readingTurn) []string {
	width := r.frameWidth()
	rows = appendArchivedTurn(rows, turn, width)
	return appendTurnStats(rows, turn, width)
}

// historyWindow returns the first visible row index and the bottommost
// legal start, honoring the stream anchor and any manual scroll position.
// The bottom is -1 when following the live turn.
func (r Model) historyWindow(total int) (start, bottom int) {
	bottom = max(0, total-r.transcriptHeight())
	if r.streamTopValid {
		bottom = max(bottom, min(r.streamTop, max(0, total-1)))
	}
	if r.historyTop < 0 {
		return bottom, bottom
	}
	return min(r.historyTop, bottom), bottom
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
	r.historyTop = min(max(0, start+delta), bottom)
	if r.historyTop == bottom {
		r.historyTop = -1
	}
}

// historyKey handles keys while scrolled back through the transcript.
// Navigation scrolls history; page-turn keys are inert, and Esc, End, or
// G returns to the live turn.
func (r *Model) historyKey(msg tea.KeyPressMsg) tea.Cmd {
	if isQuitKey(msg) {
		r.confirmQuit = true
		return nil
	}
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
	case tea.KeyUp:
		r.scrollHistory(-1)
	case tea.KeyDown, tea.KeySpace:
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
