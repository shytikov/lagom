package reader

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var shortcutLabels = []struct{ keys, action string }{
	{"Space / ↓ / →", "Stream the next page"},
	{"↑ / ←", "Stream the previous page"},
	{"Enter", "Finish streaming or show the next page"},
	{"Backspace", "Show the previous page"},
	{"- / + / =", "Adjust streaming speed"},
	{"Page Up / wheel", "Scroll through the transcript"},
	{"↑ / ↓", "Move one line while scrolled back"},
	{"Page Down", "Scroll down one screen"},
	{"Home / End", "Jump to the first or latest turn"},
	{"Esc", "Return to the latest turn"},
	{"? / Esc", "Close shortcuts"},
	{"q / Ctrl+C", "Quit"},
}

func helpRows(width int) []string {
	var rows []string
	for _, shortcut := range shortcutLabels {
		if width >= 45 {
			const keyWidth = 19
			key := accent.Render(shortcut.keys) + strings.Repeat(" ", keyWidth-ansi.StringWidth(shortcut.keys))
			for i, line := range wrapLines(shortcut.action, width-keyWidth) {
				if i > 0 {
					key = strings.Repeat(" ", keyWidth)
				}
				rows = append(rows, key+dim.Render(shortcut.action[line.start:line.end]))
			}
			continue
		}
		label := shortcut.keys + "  " + shortcut.action
		for _, line := range wrapLines(label, width) {
			rows = append(rows, dim.Render(label[line.start:line.end]))
		}
	}
	return rows
}

func (r Model) helpHeight() int { return r.transcriptHeight() - 2 }

func (r *Model) scrollHelp(delta int) {
	if !r.fits() {
		return
	}
	bottom := max(0, len(helpRows(r.frameWidth()))-r.helpHeight())
	r.helpOffset = min(max(0, r.helpOffset+delta), bottom)
}

func (r *Model) helpKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyCtrlC:
		return tea.Quit
	case tea.KeyEscape:
		r.helpOffset = -1
	case tea.KeyUp:
		r.scrollHelp(-1)
	case tea.KeyDown:
		r.scrollHelp(1)
	case tea.KeyPgUp:
		r.scrollHelp(-r.helpHeight())
	case tea.KeyPgDown, tea.KeySpace, tea.KeyEnter:
		r.scrollHelp(r.helpHeight())
	case tea.KeyHome:
		r.helpOffset = 0
	case tea.KeyEnd:
		if r.fits() {
			r.helpOffset = max(0, len(helpRows(r.frameWidth()))-r.helpHeight())
		}
	case tea.KeyRunes:
		if !msg.Paste && string(msg.Runes) == "q" {
			return tea.Quit
		}
	}
	return nil
}

func (r Model) appendHelp(rows []string) []string {
	lines := helpRows(r.frameWidth())
	start := min(r.helpOffset, max(0, len(lines)-r.helpHeight()))
	rows = append(rows, title.Render("Keyboard shortcuts"), "")
	return append(rows, lines[start:min(len(lines), start+r.helpHeight())]...)
}
