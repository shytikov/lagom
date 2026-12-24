package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	{"Wheel up / down", "Review history or stream the next page"},
	{"↑ / ↓", "Move one line while scrolled back"},
	{"Page Down", "Scroll down one screen"},
	{"Home / End", "Jump to the first or latest turn"},
	{"g / G", "Jump to the first or latest turn"},
	{"Ctrl+u / Ctrl+d", "Scroll history half a screen"},
	{"Esc", "Return to the latest turn"},
	{"? / Esc / x / ✕", "Close shortcuts"},
	{"q / Ctrl+C", "Ask to quit"},
}

// helpRows formats the shortcuts for width. Wide panes use a fixed-width
// key column; narrow panes join key and action into one wrapped line.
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
	width := r.helpBoxInnerWidth()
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
	if r.helpRowsCache != nil && r.helpRowsWidth == r.helpBoxInnerWidth() {
		return r.helpRowsCache
	}
	return helpRows(r.helpBoxInnerWidth())
}

// helpBoxWidth caps the floating window at 58 cells, or the frame width
// on narrow terminals.
func (r Model) helpBoxWidth() int { return min(r.frameWidth(), 58) }

// helpBoxInnerWidth is the content width inside the box border and padding.
func (r Model) helpBoxInnerWidth() int { return max(8, r.helpBoxWidth()-4) }

// helpBoxHeight fits every shortcut when the transcript is tall enough,
// otherwise fills the transcript area and scrolls.
func (r Model) helpBoxHeight() int {
	return min(r.transcriptHeight(), len(r.cachedHelpRows())+3)
}

// helpBoxRect is the box position and size in frame coordinates, centered
// over the transcript area. It is pure so mouse clicks can hit-test the
// same rectangle View renders.
func (r Model) helpBoxRect() (x, y, width, height int) {
	width, height = r.helpBoxWidth(), r.helpBoxHeight()
	return (r.frameWidth() - width) / 2, (r.transcriptHeight() - height) / 2, width, height
}

// helpHeight is the number of shortcut rows that fit below the box title.
func (r Model) helpHeight() int { return max(1, r.helpBoxHeight()-3) }

// helpBottom is the largest helpOffset that keeps the panel scrolled
// to its last row.
func (r *Model) helpBottom() int {
	return max(0, len(r.prepareHelpRows())-r.helpHeight())
}

// scrollHelp moves the help viewport by delta rows, clamped to the
// scrollable range.
func (r *Model) scrollHelp(delta int) {
	if !r.fits() {
		return
	}
	r.helpOffset = min(max(0, r.helpOffset+delta), r.helpBottom())
}

// helpKey handles keys while the shortcuts panel is open. Esc closes it;
// navigation scrolls it. Page-turn keys are inert here.
func (r *Model) helpKey(msg tea.KeyPressMsg) tea.Cmd {
	if isQuitKey(msg) {
		r.confirmQuit = true
		return nil
	}
	if delta, ok := halfPageScroll(msg, r.helpHeight()); ok {
		r.scrollHelp(delta)
		return nil
	}
	switch msg.Code {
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
			r.helpOffset = r.helpBottom()
		}
	default:
		switch msg.Text {
		case "j":
			r.scrollHelp(1)
		case "k":
			r.scrollHelp(-1)
		case "x":
			r.helpOffset = -1
		case "g":
			r.helpOffset = 0
		case "G":
			r.helpOffset = r.helpBottom()
		}
	}
	return nil
}

// helpClick closes the help window when the click lands on the close
// button or outside the box; clicks inside the box leave it open. x, y
// are frame coordinates (terminal column minus the side margin).
func (r *Model) helpClick(x, y int) {
	bx, by, bw, bh := r.helpBoxRect()
	onClose := y >= by && y <= by+1 && x >= bx+bw-3 && x < bx+bw
	outside := x < bx || x >= bx+bw || y < by || y >= by+bh
	if onClose || outside {
		r.helpOffset = -1
	}
}

// helpBox renders the shortcuts window: a rounded, bordered box with a
// title and a close button (✕), centered over the transcript.
func (r Model) helpBox() []string {
	lines := r.cachedHelpRows()
	start := min(r.helpOffset, max(0, len(lines)-r.helpHeight()))
	inner := r.helpBoxInnerWidth()
	header := title.Render("Keyboard shortcuts")
	header += strings.Repeat(" ", max(1, inner-ansi.StringWidth(header)-1)) + accent.Render("✕")
	body := append([]string{header}, lines[start:min(len(lines), start+r.helpHeight())]...)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#9A8F82")).
		Padding(0, 1).
		Render(strings.Join(body, "\n"))
	return strings.Split(box, "\n")
}

// overlayHelp splices the help box over the transcript rows at its
// centered position, replacing the cells underneath with the box.
func (r Model) overlayHelp(rows []string) []string {
	x, y, width, _ := r.helpBoxRect()
	return overlayBox(rows, r.helpBox(), x, y, width)
}

// overlayBox splices box lines over rows at frame position (x, y),
// replacing the cells underneath.
func overlayBox(rows, box []string, x, y, width int) []string {
	for i, line := range box {
		if y+i >= len(rows) {
			break
		}
		row := rows[y+i]
		left := ansi.Cut(row, 0, x)
		if gap := x - ansi.StringWidth(left); gap > 0 {
			left += strings.Repeat(" ", gap)
		}
		tail := ""
		if ansi.StringWidth(row) > x+width {
			tail = ansi.Cut(row, x+width, 1<<30)
		}
		rows[y+i] = left + line + tail
	}
	return rows
}
