package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// modalBoxWidth caps a floating window at 58 cells, or the frame width
// on narrow terminals.
func (m Model) modalBoxWidth() int {
	return min(m.frameWidth(), 58)
}

// modalInnerWidth is the content width inside a box's border and padding.
func modalInnerWidth(width int) int {
	return max(8, width-4)
}

// modalBodyRow follows the top border, title, and divider.
const modalBodyRow = 3

// modalViewport shares the layout used by drawing, scrolling, and hit tests.
type modalViewport struct {
	box     rect
	rows    int
	visible int
}

// scrollableModal sizes a panel and its viewport together so drawing,
// keyboard scrolling, and mouse hit testing use the same bounds.
func (m Model) scrollableModal(rows int) modalViewport {
	const bordersAndHeader = modalBodyRow + 1
	// Use the spacer above the composer when the divider would displace a body row.
	height := min(m.transcriptHeight()+composerGap, rows+bordersAndHeader)
	return modalViewport{
		box:     m.modalRect(m.modalBoxWidth(), height),
		rows:    rows,
		visible: max(1, height-bordersAndHeader),
	}
}

func (v modalViewport) lastOffset() int {
	return max(0, v.rows-v.visible)
}

func (v modalViewport) window(offset int) (start, end int) {
	start = min(max(0, offset), v.lastOffset())
	return start, min(v.rows, start+v.visible)
}

func (v modalViewport) overlay(rows []string, name string, body []string, palette readerPalette) []string {
	header := palette.boxHeader(name, modalInnerWidth(v.box.width))
	return v.box.overlay(rows, palette.renderModalBox(append([]string{header}, body...)))
}

// rect is a box in frame coordinates (terminal column minus the side
// margin). Floating windows use it for both rendering and click
// hit-testing, so the two cannot drift apart.
type rect struct {
	x, y          int
	width, height int
}

// modalRect centers a box of the given size over the transcript area,
// in frame coordinates. It is pure so mouse clicks can hit-test the
// same rectangle View renders.
func (m Model) modalRect(width, height int) rect {
	return rect{
		x:     (m.frameWidth() - width) / 2,
		y:     max(0, (m.transcriptHeight()-height)/2),
		width: width, height: height,
	}
}

// scrollModalOffset moves a panel's scroll offset by delta, clamped
// to the scrollable range.
func scrollModalOffset(offset, delta, bottom int) int {
	return min(max(0, offset+delta), bottom)
}

// boxHeader renders a box title with a close button (✕) right-aligned
// within inner.
func (palette readerPalette) boxHeader(titleText string, inner int) string {
	header := readerHeaderStyle.Render(titleText)
	return header + strings.Repeat(" ", max(1, inner-ansi.StringWidth(header)-1)) + palette.accent.Render("✕")
}

// renderModalBox draws body lines in a rounded, bordered box with one
// cell of horizontal padding.
func (palette readerPalette) renderModalBox(body []string) []string {
	inner := 0
	for _, row := range body {
		inner = max(inner, ansi.StringWidth(row))
	}
	rule := strings.Repeat("─", inner+2)
	side := readerDimStyle.Render("│")
	lines := []string{readerDimStyle.Render("╭" + rule + "╮")}
	for i, row := range body {
		padding := strings.Repeat(" ", inner-ansi.StringWidth(row)+1)
		lines = append(lines, side+" "+row+padding+side)
		if i == 0 {
			lines = append(lines, readerDimStyle.Render("├"+rule+"┤"))
		}
	}
	return append(lines, readerDimStyle.Render("╰"+rule+"╯"))
}

// overlayBox replaces the cells under each box row. If a box edge
// crosses a wide grapheme, pad its uncovered cells to keep the row aligned.
func (at rect) overlay(rows, box []string) []string {
	right := at.x + at.width
	for i, line := range box {
		if at.y+i >= len(rows) {
			break
		}
		row := rows[at.y+i]
		left := ansi.Cut(row, 0, at.x)
		if gap := at.x - ansi.StringWidth(left); gap > 0 {
			left += strings.Repeat(" ", gap)
		}

		var tail string
		if rowWidth := ansi.StringWidth(row); rowWidth > right {
			tail = ansi.TruncateLeft(row, right, "")
			if overlap := right + ansi.StringWidth(tail) - rowWidth; overlap > 0 {
				_, width := ansi.FirstGraphemeCluster(ansi.Strip(tail), ansi.GraphemeWidth)
				tail = strings.Repeat(" ", max(0, width-overlap)) + ansi.TruncateLeft(tail, width, "")
			}
		}
		rows[at.y+i] = left + line + tail
	}
	return rows
}

// contains reports whether (x, y) is inside the box.
func (b rect) contains(x, y int) bool {
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

// isClose reports whether a click landed on the close button in the
// top-right of the box.
func (b rect) isClose(x, y int) bool {
	return y >= b.y && y <= b.y+1 && x >= b.x+b.width-3 && x < b.x+b.width
}

// dismissesOnClick reports whether the click hit the close button or fell outside the box.
func (b rect) dismissesOnClick(x, y int) bool {
	return b.isClose(x, y) || !b.contains(x, y)
}

// handleKey applies navigation keys to an open panel.
// Half-page scrolls work, arrows and j/k move one row, PageUp
// and PageDown (and Space) move a page, Home/g jump to the top, End/G
// to the bottom, and Esc/x close. Enter is delegated to onEnter, which
// may be nil when Enter should scroll a page instead.
func (v modalViewport) handleKey(msg tea.KeyPressMsg, offset *int, bottom int, onEnter func() tea.Cmd) tea.Cmd {
	visible := v.visible
	switch msg.Code {
	case tea.KeyEscape:
		*offset = -1
	case tea.KeyUp:
		*offset = scrollModalOffset(*offset, -1, bottom)
	case tea.KeyDown:
		*offset = scrollModalOffset(*offset, 1, bottom)
	case tea.KeyPgUp:
		*offset = scrollModalOffset(*offset, -visible, bottom)
	case tea.KeyPgDown, tea.KeySpace:
		*offset = scrollModalOffset(*offset, visible, bottom)
	case tea.KeyHome:
		*offset = 0
	case tea.KeyEnd:
		*offset = bottom
	case tea.KeyEnter:
		if onEnter != nil {
			return onEnter()
		}
		*offset = scrollModalOffset(*offset, visible, bottom)
	default:
		switch msg.Text {
		case "j":
			*offset = scrollModalOffset(*offset, 1, bottom)
		case "k":
			*offset = scrollModalOffset(*offset, -1, bottom)
		case "x":
			*offset = -1
		case "g":
			*offset = 0
		case "G":
			*offset = bottom
		}
	}
	return nil
}
