package reader

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// confirmQuitKey resolves the quit dialog: y or Enter confirms, every
// other key cancels, so an accidental second q cannot exit.
func (r *Model) confirmQuitKey(msg tea.KeyMsg) tea.Cmd {
	switch {
	case msg.Type == tea.KeyEnter:
		return tea.Quit
	case msg.Type == tea.KeyRunes && !msg.Paste && string(msg.Runes) == "y":
		return tea.Quit
	}
	r.confirmQuit = false
	return nil
}

// quitBoxWidth caps the confirmation window at 40 cells, or the frame
// width on narrow terminals.
func (r Model) quitBoxWidth() int { return min(r.frameWidth(), 40) }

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
		accent.Render("[y] Quit") + strings.Repeat(" ", 6) + dim.Render("[n] Stay"),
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

// quitClick reports whether the click confirms quitting. Clicking the
// Quit button confirms; Stay, ✕, outside, or anywhere else cancels.
func (r *Model) quitClick(x, y int) bool {
	bx, by, bw, bh := r.quitBoxRect()
	switch {
	case y == by+3 && x >= bx+2 && x < bx+2+len("[y] Quit"):
		return true
	case y == by+3 && x >= bx+2+len("[y] Quit")+6 && x < bx+2+len("[y] Quit")+6+len("[n] Stay"):
		r.confirmQuit = false
	case y >= by && y <= by+1 && x >= bx+bw-3 && x < bx+bw:
		r.confirmQuit = false
	case x < bx || x >= bx+bw || y < by || y >= by+bh:
		r.confirmQuit = false
	default:
		r.confirmQuit = false
	}
	return false
}
