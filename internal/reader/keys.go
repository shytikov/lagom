package reader

import tea "charm.land/bubbletea/v2"

// handleKey handles exit keys before routing input to open dialogs.
// Other global shortcuts run before navigation in the help, contents,
// history, or live reading view.
func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if isExitKey(msg) {
		return tea.Quit
	}
	if m.overlays.search.open {
		return m.searchKey(msg)
	}
	if msg.String() == "p" {
		m.paperMode = !m.paperMode
		if m.width > 0 && m.height > 0 {
			m.layoutHistory()
		}
		if m.liveCache != nil {
			// The palette changed, so rebuild the visible turn with its new colors.
			m.liveCache.valid = false
		}
		m.overlays.help.rows = nil
		m.PersistSession()
		return nil
	}
	if m.overlays.info.offset >= 0 {
		if msg.String() == "i" {
			m.overlays.info.offset = -1
			return nil
		}
		_, viewport := m.bookInfoLayout()
		return viewport.handleKey(msg, &m.overlays.info.offset, viewport.lastOffset(), nil)
	}
	if !m.fits() {
		return nil
	}
	if m.overlays.picker.offset >= 0 {
		if msg.String() == "s" {
			m.closeSessions()
			return nil
		}
		return m.sessionsKey(msg)
	}
	key := msg.String()
	switch key {
	case "/", "ctrl+f":
		m.openSearch()
		return nil
	case "t":
		if m.overlays.toc.offset >= 0 {
			m.overlays.toc.offset = -1
		} else {
			m.openTOC()
		}
		return nil
	case "s":
		m.openSessions()
		return nil
	case "i":
		m.openBookInfo()
		return nil
	case "?":
		m.openHelpWindow()
		return nil
	}
	if m.overlays.toc.offset >= 0 {
		return m.tocKey(msg)
	}
	if m.overlays.help.offset >= 0 {
		return m.helpKey(msg)
	}
	if key == "r" {
		return m.restreamCurrentTurn()
	}
	switch key {
	case "n":
		return m.findMatch(m.overlays.search.pattern, false, true)
	case "N":
		return m.findMatch(m.overlays.search.pattern, true, true)
	}
	if top, ok := historyJump(msg); ok {
		m.historyTop = top
		return nil
	}
	if m.historyTop >= 0 {
		return m.historyKey(msg)
	}
	if key == "ctrl+h" {
		return m.jumpToPage(m.current-1, true)
	}
	switch key {
	case "h", "k":
		return m.reviewAdjacentPage(-1)
	case "j", "l":
		return m.reviewAdjacentPage(1)
	}
	switch msg.Code {
	case tea.KeyDown, tea.KeyRight, tea.KeySpace, tea.KeyPgDown:
		return m.reviewAdjacentPage(1)
	case tea.KeyUp, tea.KeyLeft, tea.KeyPgUp, tea.KeyBackspace:
		return m.reviewAdjacentPage(-1)
	case tea.KeyHome:
		m.historyTop = 0
	case tea.KeyEnter:
		if len(m.pages) == 0 {
			return nil
		}
		if m.revealed < m.pages[m.current].end() || m.streaming {
			m.finishStream()
			m.PersistSession()
			return nil
		}
		return m.jumpToPage(m.current+1, true)
	default:
		for _, key := range msg.Text {
			switch key {
			case '-':
				return m.changeSpeed(-1)
			case '+':
				return m.changeSpeed(1)
			case '=':
				return m.setSpeed(DefaultSpeed)
			}
		}
	}
	return nil
}

// isExitKey reports whether a keypress should exit immediately.
func isExitKey(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "q", "ctrl+c":
		return true
	default:
		return false
	}
}

// historyJump maps g to the top of history and G to the bottom.
// The bottom value is -1, which is the sentinel for following the live turn.
func historyJump(msg tea.KeyPressMsg) (int, bool) {
	switch msg.Text {
	case "g":
		return 0, true
	case "G":
		return -1, true
	default:
		return 0, false
	}
}
