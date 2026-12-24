package reader

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
	"github.com/charmbracelet/x/ansi"
)

const (
	minWidth       = 28
	paneMargin     = 2
	composerRows   = 4 // Dividers above and below the input, plus the input and status line.
	composerGap    = 1
	minHeight      = 10
	responseIndent = 2
)

var (
	streamSpinner = [...]string{"◐", "◓", "◑", "◒"}
	accent        = lipgloss.NewStyle().Foreground(compat.AdaptiveColor{Light: lipgloss.Color("#087762"), Dark: lipgloss.Color("#78CDB2")})
	// dim is the terminal dim attribute, used for all secondary text:
	// footers, help, progress bars, and the transcript behind a modal.
	dim   = lipgloss.NewStyle().Faint(true)
	title = lipgloss.NewStyle().Bold(true)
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
		hint := "Enlarge terminal · q quit"
		if r.confirmQuit {
			hint = "q confirm · esc cancel"
		}
		return r.teaView(ansi.Truncate(hint, r.width, "…"))
	}
	width := r.frameWidth()
	rows := make([]string, 0, r.height)
	rows = r.appendTranscript(rows)
	for len(rows) < r.height-composerRows {
		rows = append(rows, "")
	}
	if r.helpOffset >= 0 || r.tocOffset >= 0 || r.search.open || r.confirmQuit {
		// Mute the whole transcript behind the modal; the composer
		// and the box itself stay bright.
		muteRows(rows)
	}

	rows = append(rows,
		progressBar(width, r.readingPercent()),
		r.promptRow(width),
		progressBar(width, r.chapterPercent()),
		r.footer(width),
	)
	if r.tocOffset >= 0 {
		rows = r.overlayTOC(rows)
	}
	if r.helpOffset >= 0 {
		rows = r.overlayHelp(rows)
	}
	if r.search.open {
		rows = r.overlaySearch(rows)
	}
	if r.confirmQuit {
		rows = r.overlayQuit(rows)
	}
	return r.teaView(renderRows(rows))
}

// promptRow keeps the book under a fixed prompt and puts the current
// reading state on the right, where it stays visible as the title clips.
func (r Model) promptRow(width int) string {
	bookInfo := strings.Join(nonEmpty(r.book.Title, r.book.Author), " · ")
	if bookInfo == "" {
		bookInfo = "Untitled book"
	}
	var status string
	switch {
	case r.historyTop >= 0:
		status = dim.Render("History")
	case r.streaming:
		status = accent.Render(r.spinner()) + dim.Render(fmt.Sprintf(" %d tok/s", r.speed))
	case r.speed == InstantSpeed:
		status = dim.Render("Instant")
	case len(r.pages) > 0:
		status = dim.Render(fmt.Sprintf("%d%% read", r.readingPercent()))
	}
	available := width - responseIndent
	if status == "" {
		return accent.Render("❯ ") + title.Render(ansi.Truncate(bookInfo, available, "…"))
	}
	statusWidth := ansi.StringWidth(status)
	label := ansi.Truncate(bookInfo, available-statusWidth-2, "…")
	gap := available - ansi.StringWidth(label) - statusWidth
	return accent.Render("❯ ") + title.Render(label) + strings.Repeat(" ", gap) + status
}

func (r Model) spinner() string {
	return streamSpinner[r.workFrame%len(streamSpinner)]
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
			rows[i] = dim.Render(ansi.Strip(row))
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
	return dim.Render(strings.Repeat("━", position)) + accent.Render("·") + dim.Render(strings.Repeat("─", width-position-1))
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
	return dim.Render(status) + strings.Repeat(" ", gap) + dim.Render(controls)
}

// chapterLabel names the chapter on the current page, or "" before
// pagination.
func (r Model) chapterLabel() string {
	if section, ok := r.currentSection(); ok {
		return r.sectionLabel(section)
	}
	return ""
}

// sectionLabel names a chapter: its first heading, or "Chapter N of M"
// when the section has no heading. The caller must pass a valid
// section index.
func (r Model) sectionLabel(sectionIndex int) string {
	section := r.book.Sections[sectionIndex]
	if len(section.Headings) > 0 {
		heading := section.Headings[0]
		if heading.Start >= 0 && heading.End > heading.Start && heading.End <= len(section.Text) {
			if label := strings.Join(strings.Fields(section.Text[heading.Start:heading.End]), " "); label != "" {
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
		labels = []string{"q quit · esc stay", "q · esc"}
	case r.search.open:
		labels = []string{"esc close", "esc"}
	case r.search.running:
		labels = []string{"searching…"}
	case r.tocOffset >= 0 || r.helpOffset >= 0:
		labels = []string{"esc close", "esc"}
	case r.historyTop >= 0:
		labels = []string{"end latest · ? keys", "end · ?"}
	case r.streaming:
		labels = []string{"enter finish · ? keys", "↵ · ?"}
	case r.current+1 < len(r.pages):
		labels = []string{"space next · / search · ? keys", "space next · /", "→ · /"}
	default:
		labels = []string{"/ search · ? keys", "/ · ?", "? keys"}
	}
	for _, label := range labels {
		if ansi.StringWidth(label) <= width {
			return label
		}
	}
	return "?"
}
