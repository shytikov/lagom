package reader

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/sessions"
)

const (
	minWidth       = 28
	paneMargin     = 2
	composerRows   = 4 // Two progress bars, the book prompt, and the footer.
	composerGap    = 1
	minHeight      = 10
	responseIndent = 2
)

var (
	spinnerRunes = []rune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~░▒▓█▎▍▌▋▊▉▖▗▘▙▚▛▜▝▞▟▀▁▂▃▄▅▆▇")
)

// fits reports whether the terminal is at least the minimum size for the
// transcript and composer to be rendered.
func (m Model) fits() bool {
	return m.width >= minWidth && m.height >= minHeight
}

// frameWidth is the content width after the side margins.
func (m Model) frameWidth() int {
	return m.width - 2*paneMargin
}

// responseWidth is the text width inside the frame, minus the turn
// indent and a cell reserved for the streaming cursor.
func (m Model) responseWidth() int {
	return m.frameWidth() - responseIndent - 1
}

// transcriptHeight is the number of rows available for the transcript
// above the composer.
func (m Model) transcriptHeight() int {
	return m.height - composerRows - composerGap
}

// responseHeight is the number of rows a page can occupy: the transcript
// minus the turn separator and the gap below it.
func (m Model) responseHeight() int {
	return m.transcriptHeight() - 2 // Turn separator and gap below it.
}

// View renders the transcript and composer, then overlays any open dialog.
func (m Model) View() tea.View {
	if m.width == 0 || m.height == 0 {
		return m.teaView("")
	}
	if !m.fits() {
		hint := "Enlarge terminal · q quit"
		if m.confirmQuit {
			hint = "q confirm · esc cancel"
		}
		return m.teaView(ansi.Truncate(hint, m.width, "…"))
	}
	width := m.frameWidth()
	palette := m.palette()
	rows := make([]string, 0, m.height)
	rows = m.appendTranscript(rows)
	for len(rows) < m.height-composerRows {
		rows = append(rows, "")
	}
	if m.infoOffset >= 0 || m.helpOffset >= 0 || m.tocOffset >= 0 || m.sessionOffset >= 0 || m.search.open || m.confirmQuit || m.speedOverlay {
		// Mute the whole transcript behind the modal; the composer
		// and the box itself stay bright.
		muteRows(rows, palette.dim)
	}

	rows = append(rows,
		progressBar(width, m.readingPercent(), palette),
		m.promptRow(width),
		progressBar(width, m.chapterPercent(), palette),
		m.footer(width),
	)
	if m.speedOverlay {
		rows = m.overlaySpeed(rows)
	}
	if m.infoOffset >= 0 {
		rows = m.overlayBookInfo(rows)
	}
	if m.tocOffset >= 0 {
		rows = m.overlayTOC(rows)
	}
	if m.sessionOffset >= 0 {
		rows = m.overlaySessions(rows)
	}
	if m.helpOffset >= 0 {
		rows = m.overlayHelp(rows)
	}
	if m.search.open {
		rows = m.overlaySearch(rows)
	}
	if m.confirmQuit {
		rows = m.overlayQuit(rows)
	}
	return m.teaView(renderRows(rows))
}

// overlaySpeed draws the current token rate on the frame's right edge,
// with the marker placed logarithmically across the supported speed range.
func (m Model) overlaySpeed(rows []string) []string {
	trackHeight := m.height - composerRows
	if trackHeight <= 0 {
		return rows
	}
	position := math.Log(float64(m.speed)/float64(MinSpeed)) /
		math.Log(float64(MaxSpeed)/float64(MinSpeed)) * float64(trackHeight-1)
	marker := trackHeight - 1 - int(position+0.5)
	barX := m.frameWidth() - 1
	palette := m.palette()
	for y := 0; y < trackHeight; y++ {
		glyph := palette.accent.Render("│")
		if y == marker {
			label := fmt.Sprintf("%d tok/s", m.speed)
			labelStart := max(0, barX-ansi.StringWidth(label)-1)
			left := ansi.Cut(rows[y], 0, labelStart)
			left += strings.Repeat(" ", max(0, labelStart-ansi.StringWidth(left)))
			rows[y] = left + palette.accent.Render(label+" ┤")
		} else {
			left := ansi.Cut(rows[y], 0, barX)
			left += strings.Repeat(" ", max(0, barX-ansi.StringWidth(left)))
			rows[y] = left + glyph
		}
	}
	return rows
}

// promptRow keeps the book under a fixed prompt and puts the current
// reading state on the right, where it stays visible as the title clips.
func (m Model) promptRow(width int) string {
	palette := m.palette()
	label, status := m.promptLabels(width, palette)
	gap := width - responseIndent - ansi.StringWidth(label) - ansi.StringWidth(status)
	if status == "" {
		gap = 0
	}
	return palette.accent.Render("❯ ") + palette.header.Render(label) + strings.Repeat(" ", gap) + status
}

// promptLabels clips the book label to leave room for the session status
// on the right side of the prompt.
func (m Model) promptLabels(width int, palette readerPalette) (label, status string) {
	bookInfo := m.bookDisplayLabel()
	dimStyle := palette.dim.Italic(true)
	switch {
	case m.streaming:
		status = dimStyle.Render(m.streamingSessionLabel())
	default:
		status = dimStyle.Render(m.sessionLabel())
	}
	available := width - responseIndent
	if status != "" {
		available -= ansi.StringWidth(status) + 2
	}
	return ansi.Truncate(bookInfo, available, "…"), status
}

func (m Model) bookDisplayLabel() string {
	switch {
	case m.book.Title == "" && m.book.Author == "":
		return "Untitled book"
	case m.book.Title == "":
		return m.book.Author
	case m.book.Author == "":
		return m.book.Title
	default:
		return m.book.Title + " • " + m.book.Author
	}
}

// sessionLabel is empty before pages or a session ID are available.
func (m Model) sessionLabel() string {
	if len(m.pages) == 0 {
		return ""
	}
	id := m.session.ID
	if id == "" {
		id = sessions.ID(m.session.CachePath)
	}
	if id == "" {
		return ""
	}
	return id
}

// streamingSessionLabel animates the session ID into view over the expected stream duration.
func (m Model) streamingSessionLabel() string {
	label := m.sessionLabel()
	if label == "" {
		return ""
	}
	state := uint32(m.streamID*0x45d9f3b + m.labelFrame + 1)
	var animated strings.Builder
	animated.Grow(len(label) * 2)
	revealed := 0
	if m.streamDuration > 0 {
		revealed = min(len(label), int(time.Since(m.streamStartedAt)*time.Duration(len(label))/m.streamDuration))
	}
	for i, char := range label {
		if i < revealed {
			animated.WriteRune(char)
			continue
		}
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		animated.WriteRune(spinnerRunes[int(state)%len(spinnerRunes)])
	}
	return animated.String()
}

// clickedSessionLabel reports whether a click lands on the right-aligned
// session ID in the prompt row.
func (m Model) clickedSessionLabel(x, y int) bool {
	if y != m.height-composerRows+1 {
		return false
	}
	end := paneMargin + m.frameWidth()
	return x >= end-ansi.StringWidth(m.sessionLabel()) && x < end
}

func renderCursor(palette readerPalette) string {
	return palette.accent.Render("█")
}

// teaView configures terminal modes and supplies explicit colors in paper
// mode so the light background covers the full terminal.
func (m Model) teaView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	if m.paperMode {
		palette := m.palette()
		view.ForegroundColor = palette.foreground
		view.BackgroundColor = palette.background
	}
	return view
}

// muteRows strips existing styling from each row and re-renders it
// dimmed, so the transcript recedes behind a modal window.
func muteRows(rows []string, dimStyle lipgloss.Style) {
	etaContinuation := false
	indent := strings.Repeat(" ", ansi.StringWidth(receiptPrefix))
	for i, row := range rows {
		if row == "" {
			etaContinuation = false
			continue
		}
		plain := ansi.Strip(row)
		isReceipt := strings.HasPrefix(strings.TrimSpace(plain), strings.TrimSpace(receiptPrefix))
		isETARowStart := isReceipt && strings.Contains(plain, "finish in")
		italic := isReceipt
		if isETARowStart {
			etaContinuation = true
		} else if etaContinuation && strings.HasPrefix(plain, indent) {
			italic = true
		} else {
			etaContinuation = false
		}
		style := dimStyle
		if italic {
			style = dimStyle.Italic(true)
		} else if strings.HasPrefix(plain, "❯ ") {
			style = dimStyle.Bold(true)
		}
		rows[i] = style.Render(plain)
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

// progressBar shows completed and remaining progress with the current
// position marked by a junction.
func progressBar(width, percent int, palette readerPalette) string {
	if width <= 0 {
		return ""
	}
	position := min(width-1, max(0, percent*width/100))
	return palette.accent.Render(strings.Repeat("─", position)) + palette.accent.Render("┬") + palette.accent.Render(strings.Repeat("─", width-position-1))
}

// footer shows the current chapter on the left and the most useful
// next action on the right, right-aligned within width. The chapter
// is indented two spaces to line up under the book title, after the
// "❯ " prompt; truncating the prefixed status (not the label alone)
// keeps the indent inside the width budget for the controls.
func (m Model) footer(width int) string {
	dimStyle := m.palette().dim
	status := footerIndent + m.footerChapter(width)
	statusWidth := ansi.StringWidth(status)
	controls := m.controls(width - statusWidth - 1)
	gap := max(0, width-ansi.StringWidth(controls)-statusWidth)
	return dimStyle.Render(status) + strings.Repeat(" ", gap) + dimStyle.Render(controls)
}

const footerIndent = "  "

func (m Model) footerChapter(width int) string {
	return ansi.Truncate(m.chapterLabel(), max(0, width-2-len(footerIndent)), "…")
}

func (m Model) clickedFooterChapter(x, y int) bool {
	column := x - paneMargin - len(footerIndent)
	return y == m.height-1 && column >= 0 && column < ansi.StringWidth(m.footerChapter(m.frameWidth()))
}

// chapterLabel names the chapter on the current page, or "" before
// pagination.
func (m Model) chapterLabel() string {
	if section, ok := m.currentSection(); ok {
		return m.sectionLabel(section)
	}
	return ""
}

// sectionLabel names a chapter: its first heading, or "Chapter N of M"
// when the section has no heading. The caller must pass a valid
// section index.
func (m Model) sectionLabel(sectionIndex int) string {
	section := m.book.Sections[sectionIndex]
	if len(section.Headings) > 0 {
		heading := section.Headings[0]
		if heading.Start >= 0 && heading.End > heading.Start && heading.End <= len(section.Text) {
			if label := strings.Join(strings.Fields(section.Text[heading.Start:heading.End]), " "); label != "" {
				return label
			}
		}
	}
	return fmt.Sprintf("Chapter %d of %d", sectionIndex+1, len(m.book.Sections))
}

// controls picks the longest hint that fits width for the current state,
// falling back to "?" alone.
func (m Model) controls(width int) string {
	var labels []string
	switch {
	case m.confirmQuit:
		labels = []string{"q quit · esc stay", "q · esc"}
	case m.search.open:
		labels = []string{"esc close", "esc"}
	case m.search.cancel != nil:
		labels = []string{"searching…"}
	case m.tocOffset >= 0 || m.sessionOffset >= 0 || m.helpOffset >= 0 || m.infoOffset >= 0:
		labels = []string{"esc close", "esc"}
	case m.historyTop >= 0:
		labels = []string{"end latest · ? help", "end · ?"}
	case m.streaming:
		labels = []string{"enter finish · ? help", "↵ · ?"}
	case m.current+1 < len(m.pages):
		labels = []string{"space next · / search · ? help", "space next · /", "→ · /"}
	default:
		labels = []string{"/ search · ? help", "/ · ?", "? help"}
	}
	for _, label := range labels {
		if ansi.StringWidth(label) <= width {
			return label
		}
	}
	return "?"
}
