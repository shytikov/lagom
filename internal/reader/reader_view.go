package reader

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

const (
	minWidth       = 28
	paneMargin     = 2
	composerRows   = 4 // Dividers above and below the input, plus the input and status line.
	composerGap    = 1
	minHeight      = 10
	responseIndent = 3
)

var (
	streamSpinner  = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	accent         = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#805217", Dark: "#E5B871"})
	dim            = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#616773", Dark: "#929BAE"})
	faint          = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#747783", Dark: "#7D8594"})
	title          = lipgloss.NewStyle().Bold(true)
	chapterHeading = accent.Bold(true)
)

func (r Model) fits() bool { return r.width >= minWidth && r.height >= minHeight }

func (r Model) frameWidth() int { return r.width - 2*paneMargin }

// Set aside a cell after the text for the streaming cursor.
func (r Model) responseWidth() int { return r.frameWidth() - responseIndent - 1 }

func (r Model) transcriptHeight() int {
	return r.height - composerRows - composerGap
}

func (r Model) responseHeight() int {
	return r.transcriptHeight() - 2 // Turn separator and gap below it.
}

func (r Model) View() string {
	if r.width == 0 || r.height == 0 {
		return ""
	}
	if !r.fits() {
		return ansi.Truncate("Enlarge terminal · q quit", r.width, "…")
	}
	width := r.frameWidth()
	rows := make([]string, 0, r.height)
	if r.helpOffset >= 0 {
		rows = r.appendHelp(rows)
	} else {
		rows = r.appendTranscript(rows)
	}
	for len(rows) < r.height-composerRows {
		rows = append(rows, "")
	}

	bookInfo := strings.TrimSpace(r.book.Title)
	if r.book.Author != "" {
		if bookInfo != "" {
			bookInfo += " · "
		}
		bookInfo += r.book.Author
	}
	if bookInfo == "" {
		bookInfo = "Untitled book"
	}
	bookInfo = ansi.Truncate(bookInfo, max(0, width-3), "…")
	bookLine := title.Render(bookInfo)
	upperRule := faint.Render(strings.Repeat("─", width))
	bookIndicator := "›"
	if r.streaming {
		bookIndicator = streamSpinner[r.workFrame%len(streamSpinner)]
	}
	rows = append(rows,
		upperRule,
		accent.Render(bookIndicator+" ")+bookLine,
		faint.Render(strings.Repeat("─", width)),
		r.footer(width),
	)

	return renderRows(rows)
}

func renderRows(rows []string) string {
	margin := strings.Repeat(" ", paneMargin)
	for i, row := range rows {
		if row != "" {
			rows[i] = margin + row
		}
	}
	return strings.Join(rows, "\n")
}

func (r Model) footer(width int) string {
	status := fmt.Sprintf("%d tok/s", r.speed)
	if r.instant {
		status = "instant"
	}
	controls := r.controls(width - ansi.StringWidth(status) - 1)
	gap := max(0, width-ansi.StringWidth(controls)-ansi.StringWidth(status))
	return dim.Render(status) + strings.Repeat(" ", gap) + faint.Render(controls)
}

func (r Model) controls(width int) string {
	var labels []string
	switch {
	case r.helpOffset >= 0:
		labels = []string{"esc close", "esc"}
	case r.historyTop >= 0:
		labels = []string{"end latest · ? shortcuts", "end latest · ?", "end · ?"}
	case r.streaming:
		labels = []string{"enter finish · ? shortcuts", "enter finish · ?", "↵ · ?"}
	case r.instant:
		labels = []string{"space next · ? shortcuts", "space next · ?", "space · ?"}
	default:
		labels = []string{"? shortcuts"}
	}
	for _, label := range labels {
		if ansi.StringWidth(label) <= width {
			return label
		}
	}
	return "?"
}

func (r Model) appendTranscript(rows []string) []string {
	live := r.liveTurnRows()
	total := len(r.historyLines) + len(live)
	start, visibleHeight := r.transcriptWindow(total)
	for index := start; index < min(total, start+visibleHeight); index++ {
		if index < len(r.historyLines) {
			rows = append(rows, r.historyLines[index])
		} else {
			rows = append(rows, live[index-len(r.historyLines)])
		}
	}
	return rows
}

func (r Model) transcriptWindow(total int) (start, visibleHeight int) {
	visibleHeight = r.transcriptHeight()
	start, _ = r.historyWindow(total)
	if r.historyTop < 0 && r.streamTopValid {
		start = min(r.streamTop, max(0, total-1))
	}
	return start, visibleHeight
}

func (r *Model) anchorStreamView() {
	if r.current < 0 || r.current >= len(r.pages) {
		r.streamTopValid = false
		return
	}
	live := r.liveTurnRows()
	current := r.pages[r.current]
	futureRows := max(0, len(current.lines)-(len(live)-1))
	total := len(r.historyLines) + len(live)
	r.streamTop = max(0, total+futureRows-r.transcriptHeight())
	r.streamTopValid = true
}

func (r Model) openingRows() []string {
	var rows []string
	if r.book.Title != "" {
		rows = append(rows, title.Render(ansi.Truncate(r.book.Title, r.frameWidth(), "…")))
	}
	if r.book.Author != "" {
		rows = append(rows, dim.Render(ansi.Truncate(r.book.Author, r.frameWidth(), "…")))
	}
	return append(rows, "")
}

type liveTurnState struct {
	width, height int
	current       int
	pageAnchor    int
	revealed      int
	streaming     bool
}

type liveTurnCache struct {
	state liveTurnState
	rows  []string
	valid bool
}

func (r Model) liveTurnRows() []string {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return nil
	}
	state := liveTurnState{
		width: r.width, height: r.height, current: r.current,
		pageAnchor: r.pageAnchor, revealed: r.revealed, streaming: r.streaming,
	}
	if r.liveCache != nil && r.liveCache.valid && r.liveCache.state == state {
		return r.liveCache.rows
	}
	rows := r.buildLiveTurnRows()
	if r.liveCache != nil {
		r.liveCache.state = state
		r.liveCache.rows = rows
		r.liveCache.valid = true
	}
	return rows
}

func (r Model) buildLiveTurnRows() []string {
	rows := []string{""}

	current := r.pages[r.current]
	section := r.book.Sections[current.section]
	for i, line := range current.lines {
		if r.revealed < line.start {
			break
		}
		prefix := strings.Repeat(" ", responseIndent)
		if i == 0 {
			prefix = accent.Render("◆") + "  "
		}
		content := renderBookText(section.Text[line.start:min(line.end, r.revealed)], line.start, section.Headings)
		lastVisible := i+1 == len(current.lines) || r.revealed < current.lines[i+1].start
		switch {
		case i == 0 && r.streaming && r.revealed == current.start():
			content = dim.Render("Reading ahead…") + accent.Render("█")
		case r.streaming && lastVisible:
			content += accent.Render("█")
		}
		rows = append(rows, prefix+content)
	}
	return rows
}

func renderBookText(text string, offset int, headings []epub.Heading) string {
	// Heading spans use section offsets; a line may contain only part of one.
	index := sort.Search(len(headings), func(i int) bool { return headings[i].End > offset })
	end := offset + len(text)
	if text == "" || index == len(headings) || headings[index].Start >= end {
		return text
	}
	var result strings.Builder
	cursor := 0
	for _, heading := range headings[index:] {
		if heading.Start >= end {
			break
		}
		from := max(0, heading.Start-offset)
		to := min(len(text), heading.End-offset)
		result.WriteString(text[cursor:from])
		style := title
		if heading.Level <= 2 {
			style = chapterHeading
		}
		result.WriteString(style.Render(text[from:to]))
		cursor = to
	}
	result.WriteString(text[cursor:])
	return result.String()
}

func appendArchivedTurn(rows []string, turn readingTurn, width int) []string {
	text := strings.TrimRight(turn.text, "\n ")
	if text != "" {
		rows = append(rows, "")
		for i, line := range wrapLines(text, width-responseIndent) {
			prefix := strings.Repeat(" ", responseIndent)
			if i == 0 {
				prefix = accent.Render("◆") + "  "
			}
			rows = append(rows, prefix+renderBookText(text[line.start:line.end], turn.start+line.start, turn.headings))
		}
	}
	return append(rows, "")
}

func appendTurnStats(rows []string, turn readingTurn, width int) []string {
	if turn.words == 0 || turn.elapsed <= 0 {
		return rows
	}
	parts := []string{fmt.Sprintf("%d%% read", turn.readPercent)}
	if turn.finishIn > 0 {
		parts = append(parts, "finish in ~"+relativeDuration(turn.finishIn))
	}
	summary := strings.Join(parts, " · ")
	for i, line := range wrapLines(summary, width-4) {
		prefix := "    "
		if i == 0 {
			prefix = "  ↳ "
		}
		rows = append(rows, faint.Italic(true).Render(prefix+summary[line.start:line.end]))
	}
	return rows
}

func relativeDuration(duration time.Duration) string {
	if duration < time.Minute {
		return "under 1m"
	}
	minutes := int(duration.Round(time.Minute) / time.Minute)
	days, minutes := minutes/1440, minutes%1440
	hours, minutes := minutes/60, minutes%60
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && minutes > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}
