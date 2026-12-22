package reader

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// shortcutLabels is the source for the help panel, in display order.
var shortcutLabels = []struct{ keys, action string }{
	{"Space / ↓ / →", "Show the next page"},
	{"↑ / ←", "Show the previous page"},
	{"j / k", "Next / previous page; history line"},
	{"Enter", "Finish streaming or show the next page"},
	{"Backspace", "Show the previous page"},
	{"- / + / =", "Adjust streaming speed"},
	{"Page Up / wheel", "Scroll through the transcript"},
	{"↑ / ↓", "Move one line while scrolled back"},
	{"Page Down", "Scroll down one screen"},
	{"Home / End", "Jump to the first or latest turn"},
	{"g / G", "Jump to the first or latest turn"},
	{"Ctrl+u / Ctrl+d", "Scroll history half a screen"},
	{"Esc", "Return to the latest turn"},
	{"? / Esc", "Close shortcuts"},
	{"q / Ctrl+C", "Quit"},
}

// helpRows formats the shortcuts for width. Wide panes use a fixed-width
// key column; narrow panes join key and action into one wrapped line.
func helpRows(width int) []string {
	var rows []string
	for _, shortcut := range shortcutLabels {
		if width >= 45 {
			const keyWidth = 19
			key := accent.Render(shortcut.keys) + strings.Repeat(" ", max(0, keyWidth-ansi.StringWidth(shortcut.keys)))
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

// prepareHelpRows returns the help rows for the current frame width,
// rebuilding the cache when the width changes.
func (r *Model) prepareHelpRows() []string {
	width := r.frameWidth()
	if r.helpRowsCache == nil || r.helpRowsWidth != width {
		r.helpRowsCache = helpRows(width)
		r.helpRowsWidth = width
	}
	return r.helpRowsCache
}

// cachedHelpRows returns the cached help rows when they match the
// current frame width, otherwise computes fresh rows without caching.
// It must not mutate, so View can call it safely.
func (r Model) cachedHelpRows() []string {
	if r.helpRowsCache != nil && r.helpRowsWidth == r.frameWidth() {
		return r.helpRowsCache
	}
	return helpRows(r.frameWidth())
}

// helpHeight is the number of help rows that fit below the panel title.
func (r Model) helpHeight() int { return r.transcriptHeight() - 2 }

// scrollHelp moves the help viewport by delta rows, clamped to the
// scrollable range.
func (r *Model) scrollHelp(delta int) {
	if !r.fits() {
		return
	}
	bottom := max(0, len(r.prepareHelpRows())-r.helpHeight())
	r.helpOffset = min(max(0, r.helpOffset+delta), bottom)
}

// helpKey handles keys while the shortcuts panel is open. Esc closes it;
// navigation scrolls it. Page-turn keys are inert here.
func (r *Model) helpKey(msg tea.KeyMsg) tea.Cmd {
	if isQuitKey(msg) {
		return tea.Quit
	}
	if delta, ok := halfPageScroll(msg, r.helpHeight()); ok {
		r.scrollHelp(delta)
		return nil
	}
	switch msg.Type {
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
			r.helpOffset = max(0, len(r.prepareHelpRows())-r.helpHeight())
		}
	case tea.KeyRunes:
		if !msg.Paste {
			switch string(msg.Runes) {
			case "j":
				r.scrollHelp(1)
			case "k":
				r.scrollHelp(-1)
			case "g":
				r.helpOffset = 0
			case "G":
				r.helpOffset = max(0, len(r.prepareHelpRows())-r.helpHeight())
			}
		}
	}
	return nil
}

// appendHelp renders the shortcuts panel title and the visible window
// of help rows.
func (r Model) appendHelp(rows []string) []string {
	lines := r.cachedHelpRows()
	start := min(r.helpOffset, max(0, len(lines)-r.helpHeight()))
	rows = append(rows, title.Render("Keyboard shortcuts"), "")
	return append(rows, lines[start:min(len(lines), start+r.helpHeight())]...)
}
