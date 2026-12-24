package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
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

// quitBoxRect is the dialog position and size in frame coordinates.
func (r Model) quitBoxRect() (x, y, width, height int) {
	width, height = r.quitBoxWidth(), min(5, r.transcriptHeight())
	x, y = r.modalRect(width, height)
	return x, y, width, height
}

// quitBox renders the confirmation window: a rounded, bordered box with
// a title, a close button (✕), the question, and Quit / Stay buttons.
func (r Model) quitBox() []string {
	body := []string{
		boxHeader("Quit", modalInnerWidth(r.quitBoxWidth())),
		dim.Render("Stop reading and exit?"),
		accent.Render("[q] Quit") + strings.Repeat(" ", 6) + dim.Render("[Esc] Stay"),
	}
	return renderModalBox(body)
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
