package reader

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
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
	accent       = lipgloss.NewStyle().Foreground(
		compat.AdaptiveColor{
			Light: lipgloss.Color("#944820"),
			Dark:  lipgloss.Color("#EAA478"),
		},
	)
	// dim is the terminal dim attribute, used for all secondary text:
	// footers, help, progress bars, and the transcript behind a modal.
	dim    = lipgloss.NewStyle().Faint(true)
	header = lipgloss.NewStyle().Bold(true)
)

// fits reports whether the terminal is at least the minimum size for the
// transcript and composer to be rendered.
func (r Model) fits() bool {
	return r.width >= minWidth && r.height >= minHeight
}

// frameWidth is the content width after the side margins.
func (r Model) frameWidth() int {
	return r.width - 2*paneMargin
}

// responseWidth is the text width inside the frame, minus the turn
// indent and a cell reserved for the streaming cursor.
func (r Model) responseWidth() int {
	return r.frameWidth() - responseIndent - 1
}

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

// View renders the transcript and composer, then overlays any open dialog.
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
	palette := r.palette()
	rows := make([]string, 0, r.height)
	rows = r.appendTranscript(rows)
	for len(rows) < r.height-composerRows {
		rows = append(rows, "")
	}
	if r.infoOffset >= 0 || r.helpOffset >= 0 || r.tocOffset >= 0 || r.sessionOffset >= 0 || r.search.open || r.confirmQuit || r.speedOverlay {
		// Mute the whole transcript behind the modal; the composer
		// and the box itself stay bright.
		muteRows(rows, palette.dim)
	}

	rows = append(rows,
		progressBar(width, r.readingPercent(), palette),
		r.promptRow(width),
		progressBar(width, r.chapterPercent(), palette),
		r.footer(width),
	)
	if r.speedOverlay {
		rows = r.overlaySpeed(rows)
	}
	if r.infoOffset >= 0 {
		rows = r.overlayBookInfo(rows)
	}
	if r.tocOffset >= 0 {
		rows = r.overlayTOC(rows)
	}
	if r.sessionOffset >= 0 {
		rows = r.overlaySessions(rows)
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

func (r Model) overlaySpeed(rows []string) []string {
	trackHeight := r.height - composerRows
	if trackHeight <= 0 {
		return rows
	}
	position := math.Log(float64(r.speed)/float64(MinSpeed)) /
		math.Log(float64(MaxSpeed)/float64(MinSpeed)) * float64(trackHeight-1)
	marker := trackHeight - 1 - int(position+0.5)
	barX := r.frameWidth() - 1
	palette := r.palette()
	for y := 0; y < trackHeight; y++ {
		glyph := palette.accent.Render("│")
		if y == marker {
			label := fmt.Sprintf("%d tok/s", r.speed)
			labelStart := max(0, barX-ansi.StringWidth(label)-1)
			left := ansi.Cut(rows[y], 0, labelStart)
			left += strings.Repeat(" ", max(0, labelStart-ansi.StringWidth(left)))
			rows[y] = left + palette.accent.Render(label+" ") + palette.dim.Render("·")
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
func (r Model) promptRow(width int) string {
	palette := r.palette()
	label, status := r.promptLabels(width, palette)
	gap := width - responseIndent - ansi.StringWidth(label) - ansi.StringWidth(status)
	if status == "" {
		gap = 0
	}
	return palette.accent.Render("❯ ") + palette.header.Render(label) + strings.Repeat(" ", gap) + status
}

func (r Model) promptLabels(width int, palette readerPalette) (label, status string) {
	bookInfo := r.bookDisplayLabel()
	dimStyle := palette.dim.Italic(true)
	switch {
	case r.streaming:
		status = dimStyle.Render(r.streamingSessionLabel())
	default:
		status = dimStyle.Render(r.sessionLabel())
	}
	available := width - responseIndent
	if status != "" {
		available -= ansi.StringWidth(status) + 2
	}
	return ansi.Truncate(bookInfo, available, "…"), status
}

func (r Model) bookDisplayLabel() string {
	switch {
	case r.book.Title == "" && r.book.Author == "":
		return "Untitled book"
	case r.book.Title == "":
		return r.book.Author
	case r.book.Author == "":
		return r.book.Title
	default:
		return r.book.Title + " • " + r.book.Author
	}
}

// sessionLabel is empty before pages or a session ID are available.
func (r Model) sessionLabel() string {
	if len(r.pages) == 0 {
		return ""
	}
	id := r.session.ID
	if id == "" {
		id = sessions.ID(r.session.CachePath)
	}
	if id == "" {
		return ""
	}
	return id
}

// streamingSessionLabel animates the session ID into view over the expected stream duration.
func (r Model) streamingSessionLabel() string {
	label := r.sessionLabel()
	if label == "" {
		return ""
	}
	state := uint32(r.streamID*0x45d9f3b + r.labelFrame + 1)
	var animated strings.Builder
	animated.Grow(len(label) * 2)
	revealed := 0
	if r.streamDuration > 0 {
		revealed = min(len(label), int(time.Since(r.streamStartedAt)*time.Duration(len(label))/r.streamDuration))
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

func (r Model) clickedSessionLabel(x, y int) bool {
	if y != r.height-composerRows+1 {
		return false
	}
	end := paneMargin + r.frameWidth()
	return x >= end-ansi.StringWidth(r.sessionLabel()) && x < end
}

func renderCursor(palette readerPalette) string {
	return palette.accent.Render("█")
}

func (r Model) teaView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	if r.paperMode {
		palette := r.palette()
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

// progressBar shows completed progress with a heavy line, remaining
// progress with a light line, and the current position with a centered dot.
func progressBar(width, percent int, palette readerPalette) string {
	if width <= 0 {
		return ""
	}
	position := min(width-1, max(0, percent*width/100))
	return palette.accent.Render(strings.Repeat("─", position)) + palette.dim.Render("·") + palette.accent.Render(strings.Repeat("─", width-position-1))
}

// footer shows the current chapter on the left and the most useful
// next action on the right, right-aligned within width. The chapter
// is indented two spaces to line up under the book title, after the
// "❯ " prompt; truncating the prefixed status (not the label alone)
// keeps the indent inside the width budget for the controls.
func (r Model) footer(width int) string {
	dimStyle := r.palette().dim
	status := footerIndent + r.footerChapter(width)
	statusWidth := ansi.StringWidth(status)
	controls := r.controls(width - statusWidth - 1)
	gap := max(0, width-ansi.StringWidth(controls)-statusWidth)
	return dimStyle.Render(status) + strings.Repeat(" ", gap) + dimStyle.Render(controls)
}

const footerIndent = "  "

func (r Model) footerChapter(width int) string {
	return ansi.Truncate(r.chapterLabel(), max(0, width-2-len(footerIndent)), "…")
}

func (r Model) clickedFooterChapter(x, y int) bool {
	column := x - paneMargin - len(footerIndent)
	return y == r.height-1 && column >= 0 && column < ansi.StringWidth(r.footerChapter(r.frameWidth()))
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
	case r.search.cancel != nil:
		labels = []string{"searching…"}
	case r.tocOffset >= 0 || r.sessionOffset >= 0 || r.helpOffset >= 0 || r.infoOffset >= 0:
		labels = []string{"esc close", "esc"}
	case r.historyTop >= 0:
		labels = []string{"end latest · ? help", "end · ?"}
	case r.streaming:
		labels = []string{"enter finish · ? help", "↵ · ?"}
	case r.current+1 < len(r.pages):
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
