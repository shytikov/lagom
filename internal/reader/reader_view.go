package reader

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

const (
	minWidth       = 28
	paneMargin     = 2
	composerRows   = 4 // Dividers above and below the input, plus the input and status line.
	composerGap    = 1
	minHeight      = 10
	responseIndent = 2 // Claude Code indents continuation lines two spaces.
)

var (
	streamSpinner = [...]string{"✻", "✳", "✶", "✷", "✵", "✴", "✸", "✹", "✺"}
	accent        = lipgloss.NewStyle().Foreground(compat.AdaptiveColor{Light: lipgloss.Color("#C85A35"), Dark: lipgloss.Color("#D97757")})
	dim           = lipgloss.NewStyle().Foreground(compat.AdaptiveColor{Light: lipgloss.Color("#616773"), Dark: lipgloss.Color("#929BAE")})
	faint         = lipgloss.NewStyle().Foreground(compat.AdaptiveColor{Light: lipgloss.Color("#747783"), Dark: lipgloss.Color("#7D8594")})
	muted         = lipgloss.NewStyle().Faint(true) // Terminal dim attribute, applied to the transcript behind a modal.
	title         = lipgloss.NewStyle().Bold(true)
)

// fits reports whether the terminal is at least the minimum size for the
// transcript and composer to be rendered.
func (r Model) fits() bool { return r.width >= minWidth && r.height >= minHeight }

// frameWidth is the content width after the side margins.
func (r Model) frameWidth() int { return r.width - 2*paneMargin }

// responseWidth is the text width inside the frame, minus the turn
// indent and a cell reserved for the streaming cursor.
func (r Model) responseWidth() int { return r.frameWidth() - responseIndent - 1 }

// transcriptHeight is the number of rows available for the transcript
// above the composer.
func (r Model) transcriptHeight() int {
	return r.height - composerRows - composerGap
}

// responseHeight is the number of rows a page can occupy: the transcript
// minus the turn separator and the gap below it.
func (r Model) responseHeight() int {
	return r.transcriptHeight() - 2 // Turn separator and gap below it.
}

// View renders the transcript or help panel plus the composer, padding
// the transcript to fill the available rows.
func (r Model) View() tea.View {
	if r.width == 0 || r.height == 0 {
		return r.teaView("")
	}
	if !r.fits() {
		return r.teaView(ansi.Truncate("Enlarge terminal · q quit", r.width, "…"))
	}
	width := r.frameWidth()
	rows := make([]string, 0, r.height)
	rows = r.appendTranscript(rows)
	for len(rows) < r.height-composerRows {
		rows = append(rows, "")
	}
	if r.helpOffset >= 0 || r.confirmQuit {
		// Mute the whole transcript behind the modal; the composer
		// and the box itself stay bright.
		muteRows(rows)
	}

	bookInfo := strings.Join(nonEmpty(r.book.Title, r.book.Author), " · ")
	if bookInfo == "" {
		bookInfo = "Untitled book"
	}
	bookInfo = ansi.Truncate(bookInfo, max(0, width-3), "…")
	bookIndicator := "❯"
	if r.streaming {
		bookIndicator = streamSpinner[r.workFrame%len(streamSpinner)]
	}
	rows = append(rows,
		progressBar(width, r.readingPercent()),
		accent.Render(bookIndicator+" ")+bookInfo,
		progressBar(width, r.chapterPercent()),
		r.footer(width),
	)
	if r.helpOffset >= 0 {
		rows = r.overlayHelp(rows)
	}
	if r.confirmQuit {
		rows = r.overlayQuit(rows)
	}
	return r.teaView(renderRows(rows))
}

func (r Model) teaView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

// muteRows strips existing styling from each row and re-renders it
// dimmed, so the transcript recedes behind a modal window.
func muteRows(rows []string) {
	for i, row := range rows {
		if row != "" {
			rows[i] = muted.Render(ansi.Strip(row))
		}
	}
}

// renderRows applies the side margin to non-empty rows and joins them.
func renderRows(rows []string) string {
	margin := strings.Repeat(" ", paneMargin)
	for i, row := range rows {
		if row != "" {
			rows[i] = margin + row
		}
	}
	return strings.Join(rows, "\n")
}

// nonEmpty returns the values that still contain text after trimming.
func nonEmpty(values ...string) []string {
	var kept []string
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			kept = append(kept, value)
		}
	}
	return kept
}

// progressBar renders a full-width double-weight bar for percent
// (clamped to 0–100): the elapsed portion is a heavy line, the
// remainder a light line, with a single · marking the current
// position. The line weight and marker, not colour, carry the progress.
func progressBar(width, percent int) string {
	if width <= 0 {
		return ""
	}
	position := min(width-1, max(0, percent*width/100))
	return faint.Render(strings.Repeat("━", position) + "·" + strings.Repeat("─", width-position-1))
}

// footer shows the current chapter on the left and the most useful
// next action on the right, right-aligned within width. The chapter
// is indented two spaces to line up under the book title, after the
// "❯ " prompt; truncating the prefixed status (not the label alone)
// keeps the indent inside the width budget for the controls.
func (r Model) footer(width int) string {
	status := ansi.Truncate("  "+r.chapterLabel(), max(0, width-2), "…")
	statusWidth := ansi.StringWidth(status)
	controls := r.controls(width - statusWidth - 1)
	gap := max(0, width-ansi.StringWidth(controls)-statusWidth)
	return dim.Render(status) + strings.Repeat(" ", gap) + faint.Render(controls)
}

// chapterLabel names the chapter on the current page: its first
// heading, or "Chapter N of M" when the section has no heading.
// It returns "" before pagination.
func (r Model) chapterLabel() string {
	if r.current < 0 || r.current >= len(r.pages) {
		return ""
	}
	sectionIndex := r.pages[r.current].section
	if sectionIndex < 0 || sectionIndex >= len(r.book.Sections) {
		return ""
	}
	section := r.book.Sections[sectionIndex]
	if len(section.Headings) > 0 {
		heading := section.Headings[0]
		if heading.Start >= 0 && heading.End > heading.Start && heading.End <= len(section.Text) {
			if label := strings.TrimSpace(section.Text[heading.Start:heading.End]); label != "" {
				return label
			}
		}
	}
	return fmt.Sprintf("Chapter %d of %d", sectionIndex+1, len(r.book.Sections))
}

// controls picks the longest hint that fits width for the current state,
// falling back to "?" alone.
func (r Model) controls(width int) string {
	var labels []string
	switch {
	case r.confirmQuit:
		labels = []string{"q / ctrl+c to quit · esc to stay", "q / ctrl+c · esc", "q · esc"}
	case r.helpOffset >= 0:
		labels = []string{"esc / x to close", "esc"}
	case r.historyTop >= 0:
		labels = []string{"end for latest · ? for shortcuts", "end for latest · ?", "end · ?"}
	case r.streaming:
		labels = []string{"enter to finish · ? for shortcuts", "enter to finish · ?", "↵ · ?"}
	case r.instant:
		labels = []string{"space for next · ? for shortcuts", "space for next · ?", "space · ?"}
	default:
		labels = []string{"? for shortcuts"}
	}
	for _, label := range labels {
		if ansi.StringWidth(label) <= width {
			return label
		}
	}
	return "?"
}

// appendTranscript splices the cached history rows and the live turn
// rows and shows the window selected by transcriptWindow.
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

// transcriptWindow returns the first row to show and how many rows fit,
// keeping the stream anchor when following the live turn.
func (r Model) transcriptWindow(total int) (start, visibleHeight int) {
	visibleHeight = r.transcriptHeight()
	start, _ = r.historyWindow(total)
	if r.historyTop < 0 && r.streamTopValid {
		start = min(r.streamTop, max(0, total-1))
	}
	return start, visibleHeight
}

// anchorStreamView pins the viewport so the live turn stays visible as
// it grows, accounting for rows the page will still add when fully
// revealed. Called whenever the live turn or page changes.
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

// openingRows renders the title and author block shown at the top of
// the transcript.
func (r Model) openingRows() []string {
	var rows []string
	if r.book.Title != "" {
		rows = append(rows, title.Render(ansi.Truncate(r.book.Title, r.frameWidth(), "…")))
	}
	if r.book.Author != "" {
		rows = append(rows, dim.Italic(true).Render(ansi.Truncate(r.book.Author, r.frameWidth(), "…")))
	}
	return append(rows, "")
}

// liveTurnState captures every input that affects the live turn's rows.
// liveTurnRows rebuilds only when one of them changes.
type liveTurnState struct {
	width, height int
	current       int
	pageAnchor    int
	revealed      int
	streaming     bool
	workFrame     int
}

// liveTurnCache memoizes the rendered live turn. View calls this on
// every frame, so the cache avoids re-wrapping and re-styling the same
// state.
type liveTurnCache struct {
	state liveTurnState
	rows  []string
	valid bool
}

// liveTurnRows returns the rendered rows for the current page, clipped
// at the revealed byte offset and cached by liveTurnState.
func (r Model) liveTurnRows() []string {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return nil
	}
	state := liveTurnState{
		width: r.width, height: r.height, current: r.current,
		pageAnchor: r.pageAnchor, revealed: r.revealed, streaming: r.streaming,
		workFrame: r.workFrame,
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

// buildLiveTurnRows renders the current page line by line, stopping at
// the first line beyond the revealed offset and appending the streaming
// cursor to the last visible line.
func (r Model) buildLiveTurnRows() []string {
	rows := []string{""}

	current := r.pages[r.current]
	section := r.book.Sections[current.section]
	for i, line := range current.lines {
		if r.revealed < line.start {
			break
		}
		content := renderBookText(section.Text[line.start:min(line.end, r.revealed)], line.start, section.Headings)
		lastVisible := i+1 == len(current.lines) || r.revealed < current.lines[i+1].start
		switch {
		case i == 0 && r.streaming && r.revealed == current.start():
			// Claude Code's thinking line: animated star, italic gray verb.
			content = accent.Render(streamSpinner[r.workFrame%len(streamSpinner)]) + " " + dim.Italic(true).Render("Reading…")
		case r.streaming && lastVisible:
			content += accent.Render("█")
		}
		rows = append(rows, turnPrefix(i)+content)
	}
	return rows
}

// turnPrefix marks the first row of a turn with a coral bullet and
// indents the rest, in the style of Claude Code's assistant turns.
func turnPrefix(i int) string {
	if i == 0 {
		return accent.Render("●") + " "
	}
	return strings.Repeat(" ", responseIndent)
}

// renderBookText styles heading portions of text, whose byte offsets are
// relative to the section start given by offset.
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
		result.WriteString(title.Render(text[from:to]))
		cursor = to
	}
	result.WriteString(text[cursor:])
	return result.String()
}

// appendArchivedTurn renders a completed turn into history rows,
// rewrapping its text at the current frame width.
func appendArchivedTurn(rows []string, turn readingTurn, width int) []string {
	text := strings.TrimRight(turn.text, "\n ")
	if text != "" {
		rows = append(rows, "")
		for i, line := range wrapLines(text, width-responseIndent) {
			rows = append(rows, turnPrefix(i)+renderBookText(text[line.start:line.end], turn.start+line.start, turn.headings))
		}
	}
	return append(rows, "")
}

// appendTurnStats appends the "N% read" receipt for a turn, with an
// ETA when one was projected. Turns with no words or no elapsed time
// get no receipt.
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
		prefix := "     "
		if i == 0 {
			prefix = "  ⎿  "
		}
		rows = append(rows, faint.Italic(true).Render(prefix+summary[line.start:line.end]))
	}
	return rows
}

// relativeDuration formats a duration compactly, dropping the smallest
// units and rounding to whole minutes. The largest two units are kept.
func relativeDuration(duration time.Duration) string {
	if duration < time.Minute {
		return "under 1m"
	}
	minutes := int(duration.Round(time.Minute) / time.Minute)
	days, minutes := minutes/1440, minutes%1440
	hours, minutes := minutes/60, minutes%60
	var parts []string
	for _, unit := range []struct {
		value int
		name  string
	}{
		{days, "d"}, {hours, "h"}, {minutes, "m"},
	} {
		if unit.value > 0 {
			parts = append(parts, fmt.Sprintf("%d%s", unit.value, unit.name))
		}
		if len(parts) == 2 {
			break
		}
	}
	return strings.Join(parts, " ")
}
