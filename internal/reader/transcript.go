package reader

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

const receiptPrefix = "  ⎿  "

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
	// The live turn occupies one separator row plus one row per page line.
	total := len(r.historyLines) + 1 + len(r.pages[r.current].lines)
	r.streamTop = max(0, total-r.transcriptHeight())
	r.streamTopValid = true
}

// openingRows renders the book header and any notice about a restored session.
func (r Model) openingRows() []string {
	palette := r.palette()
	var rows []string
	if r.book.Title != "" {
		rows = append(rows, palette.accent.Render("◆ ")+palette.title.Render(ansi.Truncate(r.book.Title, r.frameWidth()-responseIndent, "…")))
	}
	if r.book.Author != "" {
		author := ansi.Truncate(r.book.Author, r.frameWidth()-responseIndent, "…")
		rows = append(rows, strings.Repeat(" ", responseIndent)+palette.dim.Italic(true).Render(author))
	}
	rows = append(rows, "")
	if !r.restoredAt.IsZero() {
		rows = append(rows, restoreReceipt(r.session.SavedAt, r.restoredAt, r.frameWidth(), palette))
	}
	return rows
}

// restoreReceipt uses one row so the notice fits above a full page.
func restoreReceipt(savedAt, restoredAt time.Time, width int, palette readerPalette) string {
	style := palette.dim.Italic(true)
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
func (r Model) liveTurnRows() []string {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return nil
	}
	state := liveTurnState{
		width: r.width, height: r.height, current: r.current,
		pageAnchor: r.pageAnchor, revealed: r.revealed, streaming: r.streaming,
		searchMatch: r.search.match,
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
	palette := r.palette()
	rows := []string{""}

	current := r.pages[r.current]
	section := r.book.Sections[current.section]
	for i, line := range current.lines {
		if r.revealed < line.start {
			break
		}
		end := min(line.end, r.revealed)
		match := r.search.match
		var content string
		if from, to := max(line.start, match.start), min(end, match.end); match.section == current.section && from < to {
			content = renderBookText(section.Text[line.start:from], line.start, section.Headings, palette.title) +
				palette.accent.Reverse(true).Render(section.Text[from:to]) +
				renderBookText(section.Text[to:end], to, section.Headings, palette.title)
		} else {
			content = renderBookText(section.Text[line.start:end], line.start, section.Headings, palette.title)
		}
		lastVisible := i+1 == len(current.lines) || r.revealed < current.lines[i+1].start
		if r.streaming && lastVisible {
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
func renderBookText(text string, offset int, headings []epub.Heading, titleStyle lipgloss.Style) string {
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
func appendArchivedTurn(rows []string, turn *readingTurn, width int, palette readerPalette) []string {
	text := strings.TrimRight(turn.text, "\n ")
	turn.firstRow = -1
	if text != "" {
		rows = append(rows, "")
		turn.firstRow = len(rows)
		linePrefix := turnPrefix(0, palette)
		for line := range wrappedLines(text, width-responseIndent) {
			rows = append(rows, linePrefix+renderBookText(text[line.start:line.end], turn.start+line.start, turn.headings, palette.title))
			linePrefix = turnPrefix(1, palette)
		}
	}
	return append(rows, "")
}

// appendTurnETA appends the "finish in ~…" receipt for a turn when
// an ETA was projected. Turns without one get no receipt.
func appendTurnETA(rows []string, turn readingTurn, width int, palette readerPalette) []string {
	if turn.finishIn <= 0 {
		return rows
	}
	summary := "finish in ~" + relativeDuration(turn.finishIn)
	indent := ansi.StringWidth(receiptPrefix)
	prefix := receiptPrefix
	padding := strings.Repeat(" ", indent)
	for line := range wrappedLines(summary, width-indent) {
		rows = append(rows, palette.dim.Italic(true).Render(prefix+summary[line.start:line.end]))
		prefix = padding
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
