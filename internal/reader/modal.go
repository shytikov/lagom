package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// modalBoxWidth matches the reader prompt's available width.
func (m Model) modalBoxWidth() int {
	return m.frameWidth()
}

// modalInnerWidth is the content width inside a box's border and padding.
func modalInnerWidth(width int) int {
	return max(8, width-4)
}

// modalBodyRow is the first row inside a panel, below its top border.
const modalBodyRow = 1

// modalViewport shares the layout used by drawing, scrolling, and hit tests.
type modalViewport struct {
	box             rect
	rows            int
	visible         int
	progressPercent int
}

// closePanels hides the book info, help, TOC, and session panels.
func (m *Model) closePanels() {
	m.infoOffset, m.helpOffset, m.tocOffset, m.sessionOffset = -1, -1, -1, -1
}

// scrollableModal sizes a panel and its viewport together so drawing,
// keyboard scrolling, and mouse hit testing use the same bounds.
func (m Model) scrollableModal(rows int) modalViewport {
	const borderRows = modalBodyRow + 1
	height := min(m.transcriptHeight()+composerGap, rows+borderRows)
	return modalViewport{
		box:             m.modalRect(m.modalBoxWidth(), height),
		rows:            rows,
		visible:         max(1, height-borderRows),
		progressPercent: m.readingPercent(),
	}
}

func (v modalViewport) lastOffset() int {
	return max(0, v.rows-v.visible)
}

func (v modalViewport) offsetForSelection(offset, selected int) int {
	return min(v.lastOffset(), selected, max(offset, selected-v.visible+1))
}

func (v modalViewport) window(offset int) (start, end int) {
	start = min(max(0, offset), v.lastOffset())
	return start, min(v.rows, start+v.visible)
}

func (v modalViewport) overlay(rows []string, body []string, palette readerPalette) []string {
	box := renderModalBox(body, modalInnerWidth(v.box.width), palette, v.box.width, v.progressPercent)
	return v.box.overlay(rows, box)
}

// rect is a box in frame coordinates (terminal column minus the side
// margin). Floating windows use it for both rendering and click
// hit-testing, so the two cannot drift apart.
type rect struct {
	x, y          int
	width, height int
}

// modalRect places a box above the prompt row, in frame coordinates.
// It is pure so mouse clicks hit-test the same rectangle View renders.
func (m Model) modalRect(width, height int) rect {
	return rect{
		x:     0,
		y:     max(0, m.height-composerRows+1-height),
		width: width, height: height,
	}
}

// scrollModalOffset moves a panel's scroll offset by delta, clamped
// to the scrollable range.
func scrollModalOffset(offset, delta, bottom int) int {
	return min(max(0, offset+delta), bottom)
}

func renderModalBox(body []string, inner int, palette readerPalette, frameWidth, progressPercent int) []string {
	for _, row := range body {
		inner = max(inner, ansi.StringWidth(row))
	}
	rule := strings.Repeat("─", inner+2)
	side := palette.accent.Render("│")
	lines := []string{palette.accent.Render("╭" + rule + "╮")}
	for _, row := range body {
		padding := strings.Repeat(" ", inner-ansi.StringWidth(row)+1)
		lines = append(lines, side+" "+row+padding+side)
	}
	bottom := []rune("╰" + rule + "╯")
	position := progressMarkerPosition(frameWidth, progressPercent)
	if position >= 0 && position < len(bottom) {
		bottom[position] = progressMarkerRune(frameWidth, progressPercent, '├', '┤')
	}
	return append(lines, palette.accent.Render(string(bottom)))
}

func (at rect) overlay(rows, box []string) []string {
	for i, line := range box {
		row := at.y + i
		if row >= 0 && row < len(rows) {
			rows[row] = line
		}
	}
	return rows
}

// contains reports whether (x, y) is inside the box.
func (b rect) contains(x, y int) bool {
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

// dismissesOnClick reports whether a click fell outside the box.
func (b rect) dismissesOnClick(x, y int) bool {
	return !b.contains(x, y)
}

// handleKey applies navigation keys to an open panel.
// Arrows and j/k move one row, PageUp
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
