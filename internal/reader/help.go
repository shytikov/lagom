package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// shortcutLabels is the source for the help panel, in display order.
var shortcutLabels = []struct{ keys, action string }{
	{"Space / Page Down", "Show the next turn"},
	{"↓ / →", "Review or open the next turn"},
	{"↑ / ←", "Review the previous turn"},
	{"j / k", "Next / previous turn or history line"},
	{"Enter", "Finish streaming or show the next turn"},
	{"Backspace", "Show the previous turn"},
	{"- / + / =", "Adjust streaming speed"},
	{"Wheel up / down", "Scroll the transcript"},
	{"↑ / ← / ↓ / →", "Jump between turns in history"},
	{"↑ / ← at oldest", "Restart from the previous turn"},
	{"j / k", "Move one line in history"},
	{"Page Down", "Scroll down one screen"},
	{"Home / End", "Jump to the first or latest turn"},
	{"g / G", "Jump to the first or latest turn"},
	{"Ctrl+u / Ctrl+d", "Scroll history half a screen"},
	{"t", "Show table of contents"},
	{"/", "Search the book"},
	{"n / N", "Next / previous search match"},
	{"Esc", "Return to the latest turn"},
	{"? / Esc / x / ✕", "Close shortcuts"},
	{"q / Ctrl+C", "Ask to quit"},
}

// helpRows formats the shortcuts for width. Wide panes use a fixed-width
// key column. Narrow panes wrap each shortcut and its description together.
func helpRows(width int) []string {
	var rows []string
	for _, shortcut := range shortcutLabels {
		if width >= 45 {
			const keyWidth = 19
			key := shortcut.keys + strings.Repeat(" ", max(0, keyWidth-ansi.StringWidth(shortcut.keys)))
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

// prepareHelpRows returns the help rows for the current box inner width,
// rebuilding the cache when the width changes.
func (r *Model) prepareHelpRows() []string {
	width := modalInnerWidth(r.modalBoxWidth())
	if r.helpRowsCache == nil || r.helpRowsWidth != width {
		r.helpRowsCache = helpRows(width)
		r.helpRowsWidth = width
	}
	return r.helpRowsCache
}

// cachedHelpRows returns the cached help rows when they match the
// current box inner width, otherwise computes fresh rows without caching.
// It must not mutate, so View can call it safely.
func (r Model) cachedHelpRows() []string {
	if r.helpRowsCache != nil && r.helpRowsWidth == modalInnerWidth(r.modalBoxWidth()) {
		return r.helpRowsCache
	}
	return helpRows(modalInnerWidth(r.modalBoxWidth()))
}

func (r Model) helpBoxRect() rect {
	return r.scrollableModal(len(r.cachedHelpRows())).box
}

// scrollHelp moves the help viewport by delta rows, clamped to the
// scrollable range.
func (r *Model) scrollHelp(delta int) {
	if !r.fits() {
		return
	}
	viewport := r.scrollableModal(len(r.prepareHelpRows()))
	r.helpOffset = scrollModalOffset(r.helpOffset, delta, viewport.lastOffset())
}

// helpKey scrolls or closes the shortcuts panel.
func (r *Model) helpKey(msg tea.KeyPressMsg) tea.Cmd {
	viewport := r.scrollableModal(len(r.prepareHelpRows()))
	return viewport.handleKey(msg, &r.helpOffset, nil)
}

// helpClick closes the help window when the click lands on the close
// button or outside the box; clicks inside the box leave it open. x, y
// are frame coordinates (terminal column minus the side margin).
func (r *Model) helpClick(x, y int) {
	box := r.helpBoxRect()
	if box.isClose(x, y) || !box.contains(x, y) {
		r.helpOffset = -1
	}
}

func (r Model) overlayHelp(rows []string) []string {
	lines := r.cachedHelpRows()
	viewport := r.scrollableModal(len(lines))
	start, end := viewport.window(r.helpOffset)
	return viewport.overlay(rows, "Keyboard shortcuts", lines[start:end])
}
