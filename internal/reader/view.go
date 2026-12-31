package reader

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minWidth     = 28
	paneMargin   = 2
	composerRows = 4 // Two progress bars, the book prompt, and the footer.
	composerGap  = 1
	minHeight    = 10
	promptPrefix = "❯ "
)

var (
	indentLength = ansi.StringWidth(promptPrefix)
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
	return m.frameWidth() - indentLength - 1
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
	if m.loading {
		return m.teaView(m.loadingContent())
	}
	if m.width == 0 || m.height == 0 {
		return m.teaView("")
	}
	if !m.fits() {
		hint := "Enlarge terminal · q quit"
		return m.teaView(ansi.Truncate(hint, m.width, "…"))
	}
	width := m.frameWidth()
	rows := make([]string, 0, m.height)
	rows = m.appendTranscript(rows)
	for len(rows) < m.height-composerRows {
		rows = append(rows, "")
	}
	if m.infoOffset >= 0 || m.helpOffset >= 0 || m.tocOffset >= 0 || m.sessionOffset >= 0 || m.search.open || m.speedOverlay {
		// Mute the transcript behind the overlay while keeping the composer bright.
		muteRows(rows)
	}
	rows = append(rows,
		m.palette().progressBar(width, m.readingPercent()),
		m.promptRow(width),
		m.palette().progressBar(width, m.chapterPercent()),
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
	return m.teaView(renderRows(rows))
}

func (m Model) loadingContent() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if !m.fits() {
		return ansi.Truncate("Enlarge terminal · loading", m.width, "…")
	}
	width := m.frameWidth()
	rows := make([]string, m.height)
	barTop := m.height - composerRows
	rows[barTop] = m.palette().progressBar(width, 0)
	status := readerDimStyle.Italic(true).Render(m.streamingSessionLabel())
	prompt := m.renderPrompt()
	gap := width - indentLength - ansi.StringWidth(status)
	rows[barTop+1] = prompt + strings.Repeat(" ", max(0, gap)) + status
	rows[barTop+2] = m.palette().progressBar(width, 0)
	return renderRows(rows)
}

// overlaySpeed draws the current token rate on the frame's right edge,
// with the marker placed logarithmically across the supported speed range.
func (m Model) overlaySpeed(rows []string) []string {
	trackHeight := m.height - composerRows
	if trackHeight <= 0 || m.speed <= 0 {
		return rows
	}
	position := math.Log(float64(m.speed)/float64(MinSpeed)) /
		math.Log(float64(MaxSpeed)/float64(MinSpeed)) * float64(trackHeight-1)
	marker := trackHeight - 1 - int(position+0.5)
	barX := m.frameWidth() - 1
	glyph := m.palette().accent.Render("│")
	for y := 0; y < trackHeight; y++ {
		if y == marker {
			label := fmt.Sprintf("%d tok/s", m.speed)
			labelStart := max(0, barX-ansi.StringWidth(label)-1)
			left := ansi.Cut(rows[y], 0, labelStart)
			left += strings.Repeat(" ", max(0, labelStart-ansi.StringWidth(left)))
			rows[y] = left + m.palette().accent.Render(label+" ┤")
		} else {
			left := ansi.Cut(rows[y], 0, barX)
			left += strings.Repeat(" ", max(0, barX-ansi.StringWidth(left)))
			rows[y] = left + glyph
		}
	}
	if trackHeight < len(rows) && barX >= 0 {
		junction := speedProgressJunction(m.frameWidth(), m.readingPercent())
		rows[trackHeight] = ansi.Cut(rows[trackHeight], 0, barX) + m.palette().accent.Render(junction)
	}
	return rows
}

// promptRow keeps the book under a fixed prompt and puts the current
// reading state on the right, where it stays visible as the title clips.
func (m Model) promptRow(width int) string {
	label, status := m.promptLabels(width)
	gap := width - indentLength - ansi.StringWidth(label) - ansi.StringWidth(status)
	if status == "" {
		gap = 0
	}
	return m.renderPrompt() + readerHeaderStyle.Render(label) + strings.Repeat(" ", gap) + status
}

// renderCursor returns the accent block used at the active text position.
func (m Model) renderCursor() string {
	return m.palette().accent.Render("█")
}

// renderPrompt returns the accent marker shared by reader and search prompts.
func (m Model) renderPrompt() string {
	return m.palette().accent.Render(promptPrefix)
}

// promptLabels clips the book label to leave room for the session status
// on the right side of the prompt.
func (m Model) promptLabels(width int) (label, status string) {
	bookLabel := m.book.Label()
	dimStyle := readerDimStyle.Italic(true)
	switch {
	case m.streaming:
		status = dimStyle.Render(m.streamingSessionLabel())
	default:
		status = dimStyle.Render(m.sessionLabel())
	}
	available := width - indentLength
	if status != "" {
		available -= ansi.StringWidth(status) + 2
	}
	return ansi.Truncate(bookLabel, available, "…"), status
}

// sessionLabel is empty before pages or a session ID are available.
func (m Model) sessionLabel() string {
	if len(m.pages) == 0 && !m.loading {
		return ""
	}
	return m.session.SessionID()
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

// teaView configures terminal modes and applies the active palette across
// the full terminal, including blank space outside the rendered rows.
func (m Model) teaView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.ForegroundColor = m.palette().foreground
	view.BackgroundColor = m.palette().background
	return view
}

// muteRows restyles transcript rows so they recede behind an overlay.
func muteRows(rows []string) {
	for i, row := range rows {
		if row == "" {
			continue
		}
		plain := ansi.Strip(row)
		style := readerDimStyle
		switch {
		case strings.HasPrefix(plain, receiptPrefix):
			style = readerReceiptStyle
		case strings.HasPrefix(plain, promptPrefix):
			style = readerDimStyle.Bold(true)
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
func (palette readerPalette) progressBar(width, percent int) string {
	if width <= 0 {
		return ""
	}
	position := progressMarkerPosition(width, percent)
	bar := []rune(strings.Repeat("─", width))
	if width > 1 {
		bar[0] = '╶'
		bar[width-1] = '╴'
	}
	bar[position] = progressMarkerRune(width, percent, '┌', '┐')
	return palette.accent.Render(string(bar))
}

func progressMarkerRune(width, percent int, left, right rune) rune {
	position := progressMarkerPosition(width, percent)
	if position == 0 {
		return left
	}
	if position == width-1 {
		return right
	}
	return '┬'
}

func progressMarkerPosition(width, percent int) int {
	return min(width-1, max(0, percent*width/100))
}

func speedProgressJunction(width, percent int) string {
	if progressMarkerPosition(width, percent) == width-1 {
		return "┤"
	}
	return "┘"
}

// footer shows the current chapter on the left and the most useful
// next action on the right, right-aligned within width. The chapter
// is indented two spaces to line up under the book title, after the
// "❯ " prompt; truncating the prefixed status (not the label alone)
// keeps the indent inside the width budget for the controls.
func (m Model) footer(width int) string {
	dimStyle := readerDimStyle
	status := strings.Repeat(" ", indentLength) + m.footerChapter(width)
	statusWidth := ansi.StringWidth(status)
	controls := m.controls(width - statusWidth - 1)
	gap := max(0, width-ansi.StringWidth(controls)-statusWidth)
	return dimStyle.Render(status) + strings.Repeat(" ", gap) + dimStyle.Render(controls)
}

func (m Model) footerChapter(width int) string {
	return ansi.Truncate(m.chapterLabel(), max(0, width-2-indentLength), "…")
}

func (m Model) clickedFooterChapter(x, y int) bool {
	column := x - paneMargin - indentLength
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
	case m.search.open && m.search.cancel != nil:
		labels = []string{"searching… • esc close", "searching…", "esc close", "esc"}
	case m.search.open && m.search.noMatch:
		labels = []string{"no matches • enter find • esc close", "no matches • esc close", "no matches", "esc close", "esc"}
	case m.search.open:
		labels = []string{"enter find • esc close", "enter find • esc", "esc close", "esc"}
	case m.search.cancel != nil:
		labels = []string{"searching…"}
	case m.tocOffset >= 0 || m.sessionOffset >= 0 || m.helpOffset >= 0 || m.infoOffset >= 0:
		labels = []string{"esc close", "esc"}
	case m.historyTop >= 0:
		labels = []string{"end latest • ? help", "end • ?"}
	case m.streaming:
		labels = []string{"enter finish • ? help", "↵ • ?"}
	case m.current+1 < len(m.pages):
		labels = []string{"space next • / search • ? help", "space next • /", "→ • /"}
	default:
		labels = []string{"/ search • ? help", "/ • ?", "? help"}
	}
	for _, label := range labels {
		if ansi.StringWidth(label) <= width {
			return label
		}
	}
	return "?"
}
