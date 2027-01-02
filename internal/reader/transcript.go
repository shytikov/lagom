package reader

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
)

const receiptPrefix = "  ⎿ "

// appendTranscript splices the cached history rows and the live turn
// rows and shows the window selected by transcriptWindow.
func (m Model) appendTranscript(rows []string) []string {
	live := m.liveTurnRows()
	total := len(m.historyLines) + len(live)
	start, visibleHeight := m.transcriptWindow(total)
	for index := start; index < min(total, start+visibleHeight); index++ {
		if index < len(m.historyLines) {
			rows = append(rows, m.historyLines[index])
		} else {
			rows = append(rows, live[index-len(m.historyLines)])
		}
	}
	return rows
}

// transcriptWindow returns the first row to show and how many rows fit,
// keeping the stream anchor when following the live turn.
func (m Model) transcriptWindow(total int) (start, visibleHeight int) {
	visibleHeight = m.transcriptHeight()
	start, _ = m.historyWindow(total)
	if m.historyTop < 0 && m.streamTopValid {
		start = min(m.streamTop, max(0, total-1))
	}
	return start, visibleHeight
}

// anchorStreamView pins the viewport so the live turn stays visible as
// it grows, accounting for rows the page will still add when fully
// revealed. Called whenever the live turn or page changes.
func (m *Model) anchorStreamView() {
	if m.current < 0 || m.current >= len(m.pages) {
		m.streamTopValid = false
		return
	}
	// The live turn occupies one separator row plus one row per page line.
	total := len(m.historyLines) + 1 + len(m.pages[m.current].lines)
	m.streamTop = max(0, total-m.transcriptHeight())
	m.streamTopValid = true
}

// openingRows renders the book header and any notice about a restored session.
func (m Model) openingRows() []string {
	var rows []string
	if m.book.Title != "" || m.book.Author != "" {
		label := ansi.Truncate(m.book.Label(), m.frameWidth()-indentLength, "…")
		rows = append(rows, m.renderPrompt()+readerHeaderStyle.Render(label))
	}
	if !m.restoredAt.IsZero() {
		rows = append(rows, m.restoreReceipt())
	}
	return rows
}

// restoreReceipt uses one row so the notice fits above a full page.
func (m Model) restoreReceipt() string {
	modifiedAt, restoredAt := m.sessionModifiedAt, m.restoredAt
	width := m.frameWidth()
	if modifiedAt.IsZero() {
		return readerReceiptStyle.Render(receiptPrefix + "session restored")
	}

	local := modifiedAt.In(restoredAt.Location())
	when, compact := local.Format("2006-01-02 15:04"), local.Format("Jan 2 15:04")
	var day string
	if !modifiedAt.After(restoredAt) {
		switch local.Format(time.DateOnly) {
		case restoredAt.Format(time.DateOnly):
			day = "today"
		case restoredAt.AddDate(0, 0, -1).Format(time.DateOnly):
			day = "yesterday"
		}
	}
	if day != "" {
		age := "just now"
		if elapsed := restoredAt.Sub(modifiedAt).Truncate(time.Minute); elapsed > 0 {
			age = relativeDuration(elapsed) + " ago"
		}
		when = day + ", " + age
		compact = when
	}

	line := receiptPrefix + "session restored from " + when
	if ansi.StringWidth(line) > width {
		prefix := strings.TrimSpace(receiptPrefix) + " "
		line = prefix + "restored " + compact
		if ansi.StringWidth(line) > width {
			line = prefix + compact
		}
	}
	return readerReceiptStyle.Render(line)
}

// liveTurnState captures every input that affects the live turn's rows.
// liveTurnRows rebuilds only when one of them changes.
type liveTurnState struct {
	width, height int
	current       int
	pageAnchor    int
	revealed      int
	streaming     bool
	paperMode     bool
	searchMatch   searchMatch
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
func (m Model) liveTurnRows() []string {
	if m.current < 0 || m.current >= len(m.pages) || len(m.book.Sections) == 0 {
		return nil
	}
	state := liveTurnState{
		width: m.width, height: m.height, current: m.current,
		pageAnchor: m.pageAnchor, revealed: m.revealed, streaming: m.streaming,
		paperMode: m.paperMode, searchMatch: m.overlays.search.match,
	}
	if m.liveCache != nil && m.liveCache.valid && m.liveCache.state == state {
		return m.liveCache.rows
	}
	rows := m.buildLiveTurnRows()
	if m.liveCache != nil {
		m.liveCache.state = state
		m.liveCache.rows = rows
		m.liveCache.valid = true
	}
	return rows
}

// buildLiveTurnRows renders the current page line by line, stopping at
// the first line beyond the revealed offset and appending the streaming
// cursor to the last visible line.
func (m Model) buildLiveTurnRows() []string {
	rows := []string{""}

	current := m.pages[m.current]
	section := m.book.Sections[current.section]
	for i, line := range current.lines {
		if m.revealed < line.start {
			break
		}
		end := min(line.end, m.revealed)
		match := m.overlays.search.match
		var content string
		if match.overlaps(current.section, line.start, end) {
			from, to := max(line.start, match.start), min(end, match.end)
			content = renderBookText(section.Text[line.start:from], line.start, section.Headings, section.Styles, readerHeaderStyle) +
				m.palette().accent.Reverse(true).Render(section.Text[from:to]) +
				renderBookText(section.Text[to:end], to, section.Headings, section.Styles, readerHeaderStyle)
		} else {
			content = renderBookText(section.Text[line.start:end], line.start, section.Headings, section.Styles, readerHeaderStyle)
		}
		prefix := m.renderTurnPrefix(i)
		if quoteContains(section.Quotes, line.start, line.end) {
			prefix += quotePrefix
		}
		lastVisible := i+1 == len(current.lines) || m.revealed < current.lines[i+1].start
		if m.streaming && lastVisible {
			content += m.renderCursor()
		}
		rows = append(rows, prefix+content)
	}
	return rows
}

// renderTurnPrefix marks the first row of a turn and indents continuations.
func (m Model) renderTurnPrefix(lineNumber int) string {
	if lineNumber == 0 {
		return m.palette().accent.Render("●") + " "
	}
	return strings.Repeat(" ", indentLength)
}

func quoteContains(quotes []publication.QuoteSpan, start, end int) bool {
	for _, quote := range quotes {
		if quote.Start <= start && start < end && end <= quote.End {
			return true
		}
	}
	return false
}

// renderBookText styles heading portions of text, whose byte offsets are
// relative to the section start given by offset.
func renderBookText(text string, offset int, headings []publication.Heading, spans []publication.StyleSpan, titleStyle lipgloss.Style) string {
	if text == "" || (len(headings) == 0 && len(spans) == 0) {
		return text
	}
	end := offset + len(text)
	points := []int{offset, end}
	for _, heading := range headings {
		if heading.End > offset && heading.Start < end {
			points = append(points, max(offset, heading.Start), min(end, heading.End))
		}
	}
	for _, style := range spans {
		if style.End > offset && style.Start < end {
			points = append(points, max(offset, style.Start), min(end, style.End))
		}
	}
	sort.Ints(points)
	var result strings.Builder
	for i := 0; i+1 < len(points); i++ {
		start, finish := points[i], points[i+1]
		part := text[start-offset : finish-offset]
		bold := false
		var style publication.StyleKind
		for _, heading := range headings {
			if heading.Start <= start && heading.End >= finish {
				bold = true
				break
			}
		}
		for _, span := range spans {
			if span.Start <= start && span.End >= finish {
				style |= span.Kind
			}
		}
		if style != publication.None {
			part = lipgloss.NewStyle().
				Bold(style&publication.Bold != 0).
				Italic(style&publication.Italic != 0).
				Underline(style&publication.Underline != 0).
				Strikethrough(style&publication.Strikethrough != 0).
				Render(part)
		}
		if bold {
			part = titleStyle.Render(part)
		}
		result.WriteString(part)
	}
	return result.String()
}

// appendArchivedTurn wraps a completed turn and records its first text row.
func (m *Model) appendArchivedTurn(turn *readingTurn) {
	text := turn.text
	turn.firstRow = -1
	turn.rowStarts = nil
	if text != "" {
		m.historyLines = append(m.historyLines, "")
		turn.firstRow = len(m.historyLines)
		width := m.frameWidth()
		for lineNumber, line := range wrappedLinesWithQuotes(text, turn.start, width-indentLength, turn.quotes) {
			turn.rowStarts = append(turn.rowStarts, turn.start+line.start)
			linePrefix := m.renderTurnPrefix(lineNumber)
			lineText := renderBookText(text[line.start:line.end], turn.start+line.start, turn.headings, turn.styles, readerHeaderStyle)
			if quoteContains(turn.quotes, turn.start+line.start, turn.start+line.end) {
				linePrefix += quotePrefix
			}
			m.historyLines = append(m.historyLines, linePrefix+lineText)
		}
	}
}

// appendTurnETA appends chapter and book remaining-time estimates.
func (m *Model) appendTurnETA(turn *readingTurn) {
	if turn.finishBookIn <= 0 {
		return
	}
	summary := "chapter done"
	if turn.finishChapterIn > 0 {
		summary = "finishing chapter in ~" + relativeDuration(turn.finishChapterIn)
	}
	summary += " • book in ~" + relativeDuration(turn.finishBookIn)
	indent := ansi.StringWidth(receiptPrefix)
	prefix := receiptPrefix
	padding := strings.Repeat(" ", indent)
	for line := range wrappedLines(summary, m.frameWidth()-indent) {
		m.historyLines = append(m.historyLines, readerReceiptStyle.Render(prefix+summary[line.start:line.end]))
		prefix = padding
	}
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
