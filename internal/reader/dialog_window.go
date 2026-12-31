package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	bov "github.com/madicen/bubble-overlay"
	overlayv2 "github.com/madicen/bubble-overlay/v2"
)

// dialogKind identifies which panel a floating window currently shows.
type dialogKind string

const (
	dialogQuit     dialogKind = "quit"
	dialogSearch   dialogKind = "search"
	dialogSessions dialogKind = "sessions"
	dialogTOC      dialogKind = "toc"
	dialogHelp     dialogKind = "help"
	dialogInfo     dialogKind = "info"
)

type dialogWindowState struct {
	stack        *overlayv2.Stack
	kind         dialogKind
	content      string
	top, left    int
	dragging     bool
	dragX, dragY int
}

type dialogWindowModel struct{ state *dialogWindowState }

func (m Model) dialogWindowOpen() bool {
	return m.dialogWindow != nil && m.dialogWindow.stack != nil && m.dialogWindow.stack.Depth() > 0
}

func (m *Model) openHelpWindow() {
	if m.helpOffset >= 0 {
		m.helpOffset = -1
		return
	}
	m.helpOffset = 0
	m.tocOffset = -1
	m.prepareHelpRows()
}

func (dialogWindowModel) Init() tea.Cmd { return nil }

// Update lets the root keep handling each dialog's existing keys and clicks;
// the stack owns only placement, framing, and chrome gestures.
func (m dialogWindowModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, nil
}

func (m dialogWindowModel) View() tea.View {
	if m.state == nil {
		return tea.NewView("")
	}
	return tea.NewView(m.state.content)
}

func (m Model) syncDialogWindow() {
	if m.dialogWindow == nil {
		return
	}
	state := m.dialogWindow
	kind, title, rows, width, _ := m.dialogContent()
	if kind == "" {
		if state.stack != nil && state.stack.Depth() > 0 {
			state.stack.Pop()
		}
		state.kind = ""
		state.dragging = false
		return
	}
	width = max(width, ansi.StringWidth(title)+6)
	state.content = renderDialogBody(title, rows, width, m.palette())
	config := dialogWindowConfig(title)
	if state.stack == nil {
		state.stack = &overlayv2.Stack{}
	}
	modal := bov.RenderEntryModal(state.content, config, nil)
	modalWidth, modalHeight := bov.ModalCellSize(modal)
	newWindow := state.kind != kind || state.stack.Depth() == 0
	if newWindow {
		if state.stack.Depth() > 0 {
			state.stack.Pop()
		}
		state.kind = kind
		state.dragging = false
		state.stack.Push(dialogWindowModel{state: state}, config)
		state.top, state.left = config.Placement.ClampedOrigin(modalWidth, modalHeight, max(1, m.width), max(1, m.height))
	}
	state.top, state.left = bov.ClampOverlayOrigin(modalWidth, modalHeight, max(1, m.width), max(1, m.height), state.top, state.left)
	// Content is shared with the stack child so search status and selection
	// updates repaint without copying dialog state into a second model.
	state.stack.SetTopLayerOrigin(state.top, state.left)
}

func renderDialogBody(title string, rows []string, width int, palette readerPalette) string {
	width = max(width, ansi.StringWidth(title)+2)
	for _, row := range rows {
		width = max(width, ansi.StringWidth(row))
	}
	rule := strings.Repeat("─", width+2)
	close := palette.accent.Render("×")
	headerText := readerHeaderStyle.Render(title)
	header := headerText + strings.Repeat(" ", max(1, width-ansi.StringWidth(title)-1)) + close
	lines := []string{readerDimStyle.Render("╭" + rule + "╮")}
	lines = append(lines, readerDimStyle.Render("│ ")+header+readerDimStyle.Render(" │"))
	lines = append(lines, readerDimStyle.Render("├"+rule+"┤"))
	for _, row := range rows {
		padding := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))
		lines = append(lines, readerDimStyle.Render("│ ")+row+padding+readerDimStyle.Render(" │"))
	}
	lines = append(lines, readerDimStyle.Render("╰"+rule+"╯"))
	return strings.Join(lines, "\n")
}

func (m Model) dialogContent() (kind dialogKind, title string, rows []string, width int, box rect) {
	switch {
	case m.confirmQuit:
		width = modalInnerWidth(m.quitBoxWidth())
		gap := min(6, width-len("[q] Quit")-len("[Esc] Stay"))
		quit, stay := "[q] Quit", "[Esc] Stay"
		if m.quitSelected {
			quit = m.palette().accent.Render(quit)
		} else {
			stay = m.palette().accent.Render(stay)
		}
		rows = []string{ansi.Truncate("Stop reading and exit?", width, "…"), "", quit + strings.Repeat(" ", gap) + stay}
		return dialogQuit, "Quit", rows, width, m.quitBoxRect()
	case m.search.open:
		box := m.searchBoxRect()
		width = modalInnerWidth(box.width)
		query := m.search.draft
		for cut := max(0, ansi.StringWidth(query)-(width-3)); cut > 0; cut++ {
			tail := ansi.TruncateLeft(query, cut, "")
			if ansi.StringWidth(tail) <= width-3 {
				query = tail
				break
			}
		}
		status := m.palette().accent.Render("[Enter] Find") + " · Esc"
		switch {
		case m.search.cancel != nil:
			status = "Searching…"
		case m.search.noMatch:
			status = "No matches"
		}
		rows = []string{m.renderPrompt() + query + m.renderCursor(), "", status}
		return dialogSearch, "Search book", rows, width, box
	case m.sessionOffset >= 0:
		v := m.sessionViewport()
		start, end := v.window(m.sessionOffset)
		width = modalInnerWidth(v.box.width)
		for i, entry := range m.sessionEntries[start:min(end, len(m.sessionEntries))] {
			label := ansi.Truncate(entry.label, width-2, "…")
			if start+i == m.sessionSelected {
				rows = append(rows, m.renderPrompt()+label)
			} else {
				rows = append(rows, strings.Repeat(" ", indentLength)+label)
			}
		}
		if m.sessionError != "" {
			rows = append(rows, readerDimStyle.Render(ansi.Truncate("Could not open session: "+m.sessionError, width, "…")))
		}
		if m.sessionOpening {
			rows = append(rows, readerDimStyle.Render(ansi.Truncate("Opening session…", width, "…")))
		}
		if len(rows) == 0 {
			rows = append(rows, readerDimStyle.Render("No saved sessions"))
		}
		return dialogSessions, "Sessions", rows, width, v.box
	case m.tocOffset >= 0:
		v := m.tocViewport()
		start, end := v.window(m.tocOffset)
		width = modalInnerWidth(v.box.width)
		for i, entry := range m.tocEntries[start:end] {
			label := ansi.Truncate(strings.Repeat("  ", entry.depth)+entry.label, width-2, "…")
			if start+i == m.tocSelected {
				rows = append(rows, m.renderPrompt()+label)
			} else {
				rows = append(rows, strings.Repeat(" ", indentLength)+label)
			}
		}
		return dialogTOC, "Table of contents", rows, width, v.box
	case m.helpOffset >= 0:
		v := m.scrollableModal(len(m.cachedHelpRows()))
		start, end := v.window(m.helpOffset)
		width = modalInnerWidth(v.box.width)
		return dialogHelp, "Keyboard shortcuts", m.cachedHelpRows()[start:end], width, v.box
	case m.infoOffset >= 0:
		body, v := m.bookInfoLayout()
		start, end := v.window(m.infoOffset)
		width = modalInnerWidth(v.box.width)
		return dialogInfo, "Book info", body[start:end], width, v.box
	default:
		return "", "", nil, 0, rect{}
	}
}

func dialogWindowConfig(title string) bov.OverlayConfig {
	config := bov.DefaultOverlayConfig()
	config.CloseOnEscape = true
	config.CloseOnClickOutside = true
	config.WindowChrome = bov.WindowChrome{
		Enabled:   true,
		Title:     title,
		Draggable: true,
	}
	return config
}

func (m *Model) updateDialogMouse(msg tea.MouseMsg) tea.Cmd {
	state := m.dialogWindow
	if state == nil || state.stack == nil || state.stack.Depth() == 0 {
		return nil
	}
	top, ok := state.stack.Top().(dialogWindowModel)
	if !ok || top.state == nil {
		return nil
	}
	content := top.state.content
	_, title, _, _, _ := m.dialogContent()
	config := dialogWindowConfig(title)
	modal := bov.RenderEntryModal(content, config, nil)
	width, height := bov.ModalCellSize(modal)
	mouse := msg.Mouse()
	if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseLeft &&
		modalCloseGlyphAt(modal, mouse.X-state.left, mouse.Y-state.top) {
		_, cmd := state.stack.Pop()
		m.closeActiveDialog()
		state.kind = ""
		state.dragging = false
		return cmd
	}
	titleBarClick := false
	switch event := msg.(type) {
	case tea.MouseClickMsg:
		chrome := config.WindowChrome.Effective()
		titleBarClick = bov.CellInTitleBar(mouse.X, mouse.Y, state.top, state.left, width, chrome.TitleBarHeight, 0)
		if event.Button == tea.MouseLeft && bov.CellInTitleBar(mouse.X, mouse.Y, state.top, state.left, width, chrome.TitleBarHeight, bov.CloseButtonWidth) {
			state.dragging = true
			state.dragX, state.dragY = mouse.X-state.left, mouse.Y-state.top
		}
	case tea.MouseMotionMsg:
		if state.dragging {
			// Mirror the stack's drag origin so later body clicks can be mapped
			// back to the reader's existing centered-panel hit tests.
			state.top, state.left = bov.ClampOverlayOrigin(width, height, m.width, m.height, mouse.Y-state.dragY, mouse.X-state.dragX)
		}
	case tea.MouseReleaseMsg:
		state.dragging = false
	}
	cmd := state.stack.Update(msg)
	if state.stack.Depth() == 0 {
		m.closeActiveDialog()
		state.kind = ""
		state.dragging = false
		return cmd
	}
	state.stack.SetTopLayerOrigin(state.top, state.left)
	if click, ok := msg.(tea.MouseClickMsg); ok {
		if titleBarClick {
			return cmd
		}
		return tea.Batch(cmd, m.mouseClick(m.dialogMouseClick(click)))
	}
	return cmd
}

func modalCloseGlyphAt(modal string, x, y int) bool {
	if x < 0 || y < 0 {
		return false
	}
	for row, line := range strings.Split(ansi.Strip(modal), "\n") {
		if row != y {
			continue
		}
		index := strings.LastIndex(line, "×")
		return index >= 0 && ansi.StringWidth(line[:index]) == x
	}
	return false
}

func (m Model) dialogMouseClick(msg tea.MouseClickMsg) tea.MouseClickMsg {
	if m.dialogWindow == nil {
		return msg
	}
	_, _, _, _, box := m.dialogContent()
	// Existing dialog actions use their centered layout coordinates; undo the
	// window's current offset before passing body clicks into those handlers.
	dx := m.dialogWindow.left - (box.x + paneMargin)
	dy := m.dialogWindow.top - box.y
	msg.X -= dx
	msg.Y -= dy
	return msg
}

func (m *Model) closeActiveDialog() {
	if m.dialogWindow == nil {
		return
	}
	switch m.dialogWindow.kind {
	case dialogQuit:
		m.confirmQuit = false
	case dialogSearch:
		m.closeSearch()
	case dialogSessions:
		m.closeSessions()
	case dialogTOC:
		m.tocOffset = -1
	case dialogHelp:
		m.helpOffset = -1
	case dialogInfo:
		m.infoOffset = -1
	}
}
