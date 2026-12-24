package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// confirmQuitKey resolves the quit dialog: q or Ctrl+C confirms, and
// Escape cancels. Other keys leave the dialog open.
func (r *Model) confirmQuitKey(msg tea.KeyPressMsg) tea.Cmd {
	if isQuitKey(msg) {
		r.saveSession()
		return tea.Quit
	}
	if msg.Code == tea.KeyEscape {
		r.confirmQuit = false
	}
	return nil
}

// quitBoxWidth fits the longer dialog line, including border and padding,
// or the frame width on narrow terminals.
func (r Model) quitBoxWidth() int {
	contentWidth := max(
		ansi.StringWidth("Stop reading and exit?"),
		ansi.StringWidth("[q] Quit")+6+ansi.StringWidth("[Esc] Stay"),
	)
	return min(r.frameWidth(), contentWidth+4)
}

// quitBoxRect is the dialog position and size in frame coordinates,
// centered over the transcript area.
func (r Model) quitBoxRect() (x, y, width, height int) {
	width, height = r.quitBoxWidth(), min(5, r.transcriptHeight())
	return (r.frameWidth() - width) / 2, (r.transcriptHeight() - height) / 2, width, height
}

// quitBox renders the confirmation window: a rounded, bordered box with
// a title, a close button (✕), the question, and Quit / Stay buttons.
func (r Model) quitBox() []string {
	inner := max(8, r.quitBoxWidth()-4)
	header := title.Render("Quit")
	header += strings.Repeat(" ", max(1, inner-ansi.StringWidth(header)-1)) + accent.Render("✕")
	body := []string{
		header,
		dim.Render("Stop reading and exit?"),
		accent.Render("[q] Quit") + strings.Repeat(" ", 6) + dim.Render("[Esc] Stay"),
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#9A8F82")).
		Padding(0, 1).
		Render(strings.Join(body, "\n"))
	return strings.Split(box, "\n")
}

// overlayQuit splices the confirmation dialog over the transcript rows.
func (r Model) overlayQuit(rows []string) []string {
	x, y, width, _ := r.quitBoxRect()
	return overlayBox(rows, r.quitBox(), x, y, width)
}

// quitClick reports whether the click confirms quitting. Only the
// Quit button confirms; any other click dismisses the dialog.
func (r *Model) quitClick(x, y int) bool {
	bx, by, _, _ := r.quitBoxRect()
	if y == by+3 && x >= bx+2 && x < bx+2+len("[q] Quit") {
		return true
	}
	r.confirmQuit = false
	return false
}
