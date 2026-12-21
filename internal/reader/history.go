package reader

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/shytikov/lagom/internal/epub"
)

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

// Include text from previous layouts when a resize moves it off screen.
func (r Model) visibleSpan() textLine {
	if r.current < 0 || r.current >= len(r.pages) {
		return textLine{}
	}
	current := r.pages[r.current]
	return textLine{start: min(r.seen.start, current.start()), end: max(r.seen.end, r.revealed)}
}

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

// Reflowing rebuilds all archived text, so keep this O(history) work off the scroll and render paths.
func (r *Model) layoutHistory() {
	r.historyLines = r.openingRows()
	for _, turn := range r.history {
		r.historyLines = appendArchivedTurn(r.historyLines, turn, r.frameWidth())
		r.historyLines = appendTurnStats(r.historyLines, turn, r.frameWidth())
	}
}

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

func (r *Model) historyKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyCtrlC:
		return tea.Quit
	case tea.KeyEscape, tea.KeyEnd:
		r.historyTop = -1
	case tea.KeyUp:
		r.scrollHistory(-1)
	case tea.KeyDown, tea.KeySpace:
		r.scrollHistory(1)
	case tea.KeyPgUp:
		r.scrollHistory(-r.transcriptHeight())
	case tea.KeyCtrlU:
		r.scrollHistory(-max(1, r.transcriptHeight()/2))
	case tea.KeyPgDown, tea.KeyEnter:
		r.scrollHistory(r.transcriptHeight())
	case tea.KeyCtrlD:
		r.scrollHistory(max(1, r.transcriptHeight()/2))
	case tea.KeyHome:
		r.historyTop = 0
	case tea.KeyRunes:
		if !msg.Paste {
			switch string(msg.Runes) {
			case "q":
				return tea.Quit
			case "j":
				r.scrollHistory(1)
			case "k":
				r.scrollHistory(-1)
			case "g":
				r.historyTop = 0
			case "G":
				r.historyTop = -1
			case "h":
				r.historyTop = -1
			}
		}
	}
	return nil
}
