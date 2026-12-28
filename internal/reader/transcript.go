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
	palette := m.palette()
	var rows []string
	if m.book.Title != "" || m.book.Author != "" {
		label := ansi.Truncate(m.bookDisplayLabel(), m.frameWidth()-responseIndent, "…")
		rows = append(rows, palette.accent.Render("❯ ")+palette.header.Render(label))
	}
	if !m.restoredAt.IsZero() {
		rows = append(rows, m.restoreReceipt())
	}
	return rows
}

// restoreReceipt uses one row so the notice fits above a full page.
func (m Model) restoreReceipt() string {
	savedAt, restoredAt := m.session.SavedAt, m.restoredAt
	width := m.frameWidth()
	style := m.palette().dim.Italic(true)
	if savedAt.IsZero() {
		return style.Render(receiptPrefix + "session restored")
	}

	local := savedAt.In(restoredAt.Location())
	when, compact := local.Format("2006-01-02 15:04"), local.Format("Jan 2 15:04")
	var day string
	if !savedAt.After(restoredAt) {
		switch local.Format(time.DateOnly) {
		case restoredAt.Format(time.DateOnly):
			day = "today"
		case restoredAt.AddDate(0, 0, -1).Format(time.DateOnly):
			day = "yesterday"
		}
	}
	if day != "" {
		age := "just now"
		if elapsed := restoredAt.Sub(savedAt).Truncate(time.Minute); elapsed > 0 {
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
	return style.Render(line)
}

// liveTurnState captures every input that affects the live turn's rows.
// liveTurnRows rebuilds only when one of them changes.
type liveTurnState struct {
	width, height int
	current       int
	pageAnchor    int
	revealed      int
	streaming     bool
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
		searchMatch: m.search.match,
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
	palette := m.palette()
	rows := []string{""}

	current := m.pages[m.current]
	section := m.book.Sections[current.section]
	for i, line := range current.lines {
		if m.revealed < line.start {
			break
		}
		end := min(line.end, m.revealed)
		match := m.search.match
		var content string
		if from, to := max(line.start, match.start), min(end, match.end); match.section == current.section && from < to {
			content = renderBookText(section.Text[line.start:from], line.start, section.Headings, palette.header) +
				palette.accent.Reverse(true).Render(section.Text[from:to]) +
				renderBookText(section.Text[to:end], to, section.Headings, palette.header)
		} else {
			content = renderBookText(section.Text[line.start:end], line.start, section.Headings, palette.header)
		}
		lastVisible := i+1 == len(current.lines) || m.revealed < current.lines[i+1].start
		if m.streaming && lastVisible {
			content += renderCursor(palette)
		}
		rows = append(rows, turnPrefix(i, palette)+content)
	}
	return rows
}

// turnPrefix marks the first row of a turn and indents continuations.
func turnPrefix(i int, palette readerPalette) string {
	if i == 0 {
		return palette.accent.Render("●") + " "
	}
	return strings.Repeat(" ", responseIndent)
}

// renderBookText styles heading portions of text, whose byte offsets are
// relative to the section start given by offset.
func renderBookText(text string, offset int, headings []publication.Heading, titleStyle lipgloss.Style) string {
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
		result.WriteString(titleStyle.Render(text[from:to]))
		cursor = to
	}
	result.WriteString(text[cursor:])
	return result.String()
}

// appendArchivedTurn wraps a completed turn and records its first text row.
func (m *Model) appendArchivedTurn(turn *readingTurn) {
	text := turn.text
	turn.firstRow = -1
	if text != "" {
		m.historyLines = append(m.historyLines, "")
		turn.firstRow = len(m.historyLines)
		width := m.frameWidth()
		palette := m.palette()
		linePrefix := turnPrefix(0, palette)
		for line := range wrappedLines(text, width-responseIndent) {
			m.historyLines = append(m.historyLines, linePrefix+renderBookText(text[line.start:line.end], turn.start+line.start, turn.headings, palette.header))
			linePrefix = turnPrefix(1, palette)
		}
	}
	m.historyLines = append(m.historyLines, "")
}

// appendTurnETA appends a "finish in ~…" receipt when the turn has an ETA.
func (m *Model) appendTurnETA(turn *readingTurn) {
	if turn.finishIn <= 0 {
		return
	}
	summary := "finish in ~" + relativeDuration(turn.finishIn)
	indent := ansi.StringWidth(receiptPrefix)
	prefix := receiptPrefix
	padding := strings.Repeat(" ", indent)
	style := m.palette().dim.Italic(true)
	for line := range wrappedLines(summary, m.frameWidth()-indent) {
		m.historyLines = append(m.historyLines, style.Render(prefix+summary[line.start:line.end]))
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
