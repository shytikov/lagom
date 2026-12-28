package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// confirmQuitKey handles focus and activation in the quit dialog.
func (r *Model) confirmQuitKey(msg tea.KeyPressMsg) tea.Cmd {
	if isQuitKey(msg) {
		return tea.Quit
	}
	switch msg.Code {
	case tea.KeyTab:
		if r.fits() {
			r.quitSelected = !r.quitSelected
		}
	case tea.KeyEnter:
		if r.fits() && r.quitSelected {
			return tea.Quit
		}
		r.confirmQuit = false
	case tea.KeyEscape:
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
	palette := r.palette()
	inner := modalInnerWidth(r.quitBoxWidth())
	gap := min(6, inner-len("[q] Quit")-len("[Esc] Stay"))
	body := []string{
		boxHeader("Quit", inner, palette),
		ansi.Truncate("Stop reading and exit?", inner, "…"),
	}
	if r.quitBoxRect().height == modalBodyRow+4 {
		body = append(body, "")
	}
	quit, stay := "[q] Quit", "[Esc] Stay"
	if r.quitSelected {
		quit = palette.accent.Render(quit)
	} else {
		stay = palette.accent.Render(stay)
	}
	body = append(body, quit+strings.Repeat(" ", gap)+stay)
	return renderModalBox(body, palette)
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
