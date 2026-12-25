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
func (r Model) quitBoxRect() rect {
	return r.modalRect(r.quitBoxWidth(), min(modalBodyRow+4, r.transcriptHeight()+composerGap))
}

// quitBox renders the confirmation window: a rounded, bordered box with
// a title, a close button (✕), the question, and Quit / Stay buttons.
func (r Model) quitBox() []string {
	inner := modalInnerWidth(r.quitBoxWidth())
	gap := min(6, inner-len("[q] Quit")-len("[Esc] Stay"))
	body := []string{
		boxHeader("Quit", inner),
		ansi.Truncate("Stop reading and exit?", inner, "…"),
	}
	if r.quitBoxRect().height == modalBodyRow+4 {
		body = append(body, "")
	}
	body = append(body, accent.Render("[q] Quit")+strings.Repeat(" ", gap)+"[Esc] Stay")
	return renderModalBox(body)
}

// overlayQuit splices the confirmation dialog over the transcript rows.
func (r Model) overlayQuit(rows []string) []string {
	return overlayBox(rows, r.quitBox(), r.quitBoxRect())
}

// quitClick reports whether the click confirms quitting. Only the
// Quit button confirms; any other click dismisses the dialog.
func (r *Model) quitClick(x, y int) bool {
	box := r.quitBoxRect()
	if y == box.y+box.height-2 && x >= box.x+2 && x < box.x+2+len("[q] Quit") {
		return true
	}
	r.confirmQuit = false
	return false
}
