package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// shortcutLabels is the source for the help panel, in display order.
var shortcutLabels = []struct{ keys, action string }{
	{"Space / PgDn", "Show or review the next turn"},
	{"Backspace / PgUp", "Show or review the previous turn"},
	{"Enter", "Finish streaming or show the next turn"},
	{"- / + / =", "- slower, + faster, = default speed"},
	{"Wheel up / down", "Scroll the transcript or open panel"},
	{"Home / g", "Jump to the beginning of the book"},
	{"End / G", "Jump to the end of the book"},
	{"Shift+←/↑ / H/K", "Go to the previous chapter"},
	{"Shift+→/↓ / J/L", "Go to the next chapter"},
	{"r", "Re-stream the current turn"},
	{"t", "Open or close table of contents"},
	{"s", "Open or close saved sessions"},
	{"i", "Open or close book information"},
	{"p", "Toggle paper mode"},
	{"/ or Ctrl+F", "Search the book"},
	{"n / N", "Next / previous search match"},
	{"Esc", "Close dialog or return to the live turn"},
	{"?", "Open or close shortcuts"},
	{"Esc / x", "Close a panel"},
	{"q or Ctrl+C", "Quit immediately"},
}

func (m *Model) openHelp() {
	if m.overlays.help.offset >= 0 {
		m.overlays.help.offset = -1
		return
	}
	m.closePanels()
	m.overlays.help.offset = 0
	m.prepareHelpRows()
}

// helpRows formats the shortcuts for width. Wide panes use a fixed-width
// key column. Narrow panes wrap each shortcut and its description together.
func helpRows(width int) []string {
	var rows []string
	for _, shortcut := range shortcutLabels {
		if width >= 45 {
			const keyWidth = 19
			key := readerHeaderStyle.Render(shortcut.keys) + strings.Repeat(" ", max(0, keyWidth-ansi.StringWidth(shortcut.keys)))
			for i, line := range wrapLines(shortcut.action, width-keyWidth) {
				if i > 0 {
					key = strings.Repeat(" ", keyWidth)
				}
				rows = append(rows, key+shortcut.action[line.start:line.end])
			}
			continue
		}
		label := shortcut.keys + "  " + shortcut.action
		for _, line := range wrapLines(label, width) {
			keyEnd := min(line.end, len(shortcut.keys))
			var row string
			if line.start < keyEnd {
				row += readerHeaderStyle.Render(label[line.start:keyEnd])
			}
			if line.end > len(shortcut.keys) {
				row += label[max(line.start, len(shortcut.keys)):line.end]
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// prepareHelpRows returns the help rows for the current box inner width,
// rebuilding the cache when the width changes.
func (m *Model) prepareHelpRows() []string {
	width := overlayInnerWidth(m.frameWidth())
	if m.overlays.help.rows == nil || m.overlays.help.rowsWidth != width {
		m.overlays.help.rows = helpRows(width)
		m.overlays.help.rowsWidth = width
	}
	return m.overlays.help.rows
}

// cachedHelpRows returns the prepared rows without mutating the model.
// Callers that open the panel prepare the cache first; a miss here just
// recomputes rows for this render.
func (m Model) cachedHelpRows() []string {
	if m.overlays.help.rows != nil && m.overlays.help.rowsWidth == overlayInnerWidth(m.frameWidth()) {
		return m.overlays.help.rows
	}
	return helpRows(overlayInnerWidth(m.frameWidth()))
}

func (m Model) helpBoxRect() overlayRect {
	return m.scrollableOverlay(len(m.cachedHelpRows())).box
}

// scrollHelp moves the help viewport by delta rows, clamped to the
// scrollable range.
func (m *Model) scrollHelp(delta int) {
	if !m.fits() {
		return
	}
	viewport := m.scrollableOverlay(len(m.prepareHelpRows()))
	m.overlays.help.offset = scrollOverlayOffset(m.overlays.help.offset, delta, viewport.lastOffset())
}

// helpKey scrolls or closes the shortcuts panel.
func (m *Model) helpKey(msg tea.KeyPressMsg) tea.Cmd {
	viewport := m.scrollableOverlay(len(m.prepareHelpRows()))
	return viewport.handleKey(msg, &m.overlays.help.offset, viewport.lastOffset(), nil)
}

// helpClick closes the help window when the click lands on the close
// button or outside the box; clicks inside the box leave it open. x, y
// are frame coordinates (terminal column minus the side margin).
func (m *Model) helpClick(x, y int) {
	box := m.helpBoxRect()
	if box.dismissesOnClick(x, y) {
		m.overlays.help.offset = -1
	}
}

func (m Model) overlayHelp(rows []string) []string {
	lines := m.cachedHelpRows()
	viewport := m.scrollableOverlay(len(lines))
	start, end := viewport.window(m.overlays.help.offset)
	return viewport.overlay(rows, lines[start:end], m.palette())
}
