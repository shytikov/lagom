package reader

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// overlayState groups the state owned by each reader panel.
type overlayState struct {
	info   infoState
	help   helpState
	toc    tocState
	picker pickerState
	search bookSearch
	speed  speedState
}

// infoState stores the book information panel's scroll offset.
type infoState struct {
	offset int // -1 hides Book info.
}

// helpState stores the shortcuts panel position and width-specific rows.
type helpState struct {
	offset    int // -1 hides the shortcuts panel.
	rowsWidth int
	rows      []string
}

// tocState stores the entries and selection for the contents panel.
type tocState struct {
	selected int
	offset   int // -1 hides the table of contents.
	entries  []tocEntry
}

// pickerState stores the saved-session list and any pending open request.
type pickerState struct {
	entries  []sessionEntry
	offset   int // -1 hides the picker.
	selected int
	err      string
	opening  bool   // Prevent repeated Enter from launching duplicate book loads.
	openID   uint64 // Rejects results from canceled or superseded loads.
}

// speedState tracks the temporary speed indicator and its expiration ID.
type speedState struct {
	open bool
	id   uint64
}

// overlayInnerWidth is the content width inside a box's border and padding.
func overlayInnerWidth(width int) int {
	return max(8, width-4)
}

// overlayBodyRow is the first row inside a panel, below its top border.
const overlayBodyRow = 1

// overlayViewport shares the layout used by drawing, scrolling, and hit tests.
type overlayViewport struct {
	box             overlayRect
	rows            int
	visible         int
	progressPercent int
}

// closePanels hides the book info, help, TOC, and session panels.
func (m *Model) closePanels() {
	m.overlays.info.offset, m.overlays.help.offset, m.overlays.toc.offset, m.overlays.picker.offset = -1, -1, -1, -1
}

// scrollableOverlay sizes a panel and its viewport together from the number
// of body rows, so drawing, keyboard scrolling, and mouse hit testing agree.
func (m Model) scrollableOverlay(rows int) overlayViewport {
	const borderRows = overlayBodyRow + 1
	height := min(m.transcriptHeight()+composerGap, rows+borderRows)
	return overlayViewport{
		box:             m.overlayBounds(height),
		rows:            rows,
		visible:         max(1, height-borderRows),
		progressPercent: m.readingPercent(),
	}
}

func (v overlayViewport) lastOffset() int {
	return max(0, v.rows-v.visible)
}

func (v overlayViewport) offsetForSelection(offset, selected int) int {
	return min(v.lastOffset(), selected, max(offset, selected-v.visible+1))
}

func (v overlayViewport) window(offset int) (start, end int) {
	start = min(max(0, offset), v.lastOffset())
	return start, min(v.rows, start+v.visible)
}

func (v overlayViewport) overlay(rows []string, body []string, palette readerPalette) []string {
	box := renderOverlayBox(body, overlayInnerWidth(v.box.width), palette, v.box.width, v.progressPercent)
	return v.box.overlay(rows, box)
}

// overlayRect is a box in frame coordinates (terminal column minus the side
// margin). Floating windows use it for both rendering and click
// hit-testing, so the two cannot drift apart.
type overlayRect struct {
	x, y          int
	width, height int
}

// overlayBounds places a box of the given height above the prompt row.
// It is pure so mouse clicks hit-test the same rectangle View renders.
func (m Model) overlayBounds(height int) overlayRect {
	return overlayRect{
		x:     0,
		y:     max(0, m.height-composerRows+1-height),
		width: m.frameWidth(), height: height,
	}
}

// overlaySpeed draws the current token rate on the frame's right edge,
// with the marker placed logarithmically across the supported speed range.
func (m Model) overlaySpeed(rows []string) []string {
	trackHeight := m.height - composerRows
	if trackHeight <= 0 || m.speed <= 0 {
		return rows
	}
	position := math.Log(float64(m.speed)/float64(MinSpeed)) /
		math.Log(float64(MaxSpeed)/float64(MinSpeed)) * float64(trackHeight-1)
	marker := trackHeight - 1 - int(position+0.5)
	barX := m.frameWidth() - 1
	glyph := m.palette().accent.Render("│")
	for y := 0; y < trackHeight; y++ {
		if y == marker {
			label := fmt.Sprintf("%d tok/s", m.speed)
			labelStart := max(0, barX-ansi.StringWidth(label)-1)
			left := ansi.Cut(rows[y], 0, labelStart)
			left += strings.Repeat(" ", max(0, labelStart-ansi.StringWidth(left)))
			rows[y] = left + m.palette().accent.Render(label+" ┤")
		} else {
			left := ansi.Cut(rows[y], 0, barX)
			left += strings.Repeat(" ", max(0, barX-ansi.StringWidth(left)))
			rows[y] = left + glyph
		}
	}
	if trackHeight < len(rows) && barX >= 0 {
		junction := speedProgressJunction(m.frameWidth(), m.readingPercent())
		rows[trackHeight] = ansi.Cut(rows[trackHeight], 0, barX) + m.palette().accent.Render(junction)
	}
	return rows
}

// scrollOverlayOffset moves a panel's scroll offset by delta, clamped
// to the scrollable range.
func scrollOverlayOffset(offset, delta, bottom int) int {
	return min(max(0, offset+delta), bottom)
}

func renderOverlayBox(body []string, inner int, palette readerPalette, frameWidth, progressPercent int) []string {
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
		bottom[position] = progressMarkerRune(position, frameWidth, '├', '┤')
	}
	return append(lines, palette.accent.Render(string(bottom)))
}

func (at overlayRect) overlay(rows, box []string) []string {
	for i, line := range box {
		row := at.y + i
		if row >= 0 && row < len(rows) {
			rows[row] = line
		}
	}
	return rows
}

// contains reports whether (x, y) is inside the box.
func (b overlayRect) contains(x, y int) bool {
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

// dismissesOnClick reports whether a click fell outside the box.
func (b overlayRect) dismissesOnClick(x, y int) bool {
	return !b.contains(x, y)
}

// handleKey applies navigation keys to an open panel.
// Arrows and j/k move one row, PageUp
// and PageDown (and Space) move a page, Home/g jump to the top, End/G
// to the bottom, and Esc/x close. Enter is delegated to onEnter, which
// may be nil when Enter should scroll a page instead.
func (v overlayViewport) handleKey(msg tea.KeyPressMsg, offset *int, bottom int, onEnter func() tea.Cmd) tea.Cmd {
	visible := v.visible
	switch msg.Code {
	case tea.KeyEscape:
		*offset = -1
	case tea.KeyUp:
		*offset = scrollOverlayOffset(*offset, -1, bottom)
	case tea.KeyDown:
		*offset = scrollOverlayOffset(*offset, 1, bottom)
	case tea.KeyPgUp:
		*offset = scrollOverlayOffset(*offset, -visible, bottom)
	case tea.KeyPgDown, tea.KeySpace:
		*offset = scrollOverlayOffset(*offset, visible, bottom)
	case tea.KeyHome:
		*offset = 0
	case tea.KeyEnd:
		*offset = bottom
	case tea.KeyEnter:
		if onEnter != nil {
			return onEnter()
		}
		*offset = scrollOverlayOffset(*offset, visible, bottom)
	default:
		switch msg.Text {
		case "j":
			*offset = scrollOverlayOffset(*offset, 1, bottom)
		case "k":
			*offset = scrollOverlayOffset(*offset, -1, bottom)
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
