package reader

import tea "charm.land/bubbletea/v2"

// handleKey gives open quit and search dialogs first access to keys.
// Other global shortcuts run before navigation in the help, contents,
// history, or live reading view.
func (r *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if isInterruptKey(msg) {
		return tea.Quit
	}
	if r.confirmQuit {
		return r.confirmQuitKey(msg)
	}
	if r.search.open {
		return r.searchKey(msg)
	}
	if isQuitKey(msg) {
		r.confirmQuit = true
		r.quitSelected = true
		return nil
	}
	if msg.String() == "p" {
		r.paperMode = !r.paperMode
		if r.width > 0 && r.height > 0 {
			r.layoutHistory()
		}
		if r.liveCache != nil {
			r.liveCache.valid = false
		}
		r.helpRowsCache = nil
		r.PersistSession()
		return nil
	}
	if r.infoOffset >= 0 {
		if msg.String() == "i" {
			r.infoOffset = -1
			return nil
		}
		_, viewport := r.bookInfoLayout()
		return viewport.handleKey(msg, &r.infoOffset, viewport.lastOffset(), nil)
	}
	if !r.fits() {
		return nil
	}
	if r.sessionOffset >= 0 {
		if msg.String() == "s" {
			r.sessionOffset = -1
			return nil
		}
		return r.sessionsKey(msg)
	}
	key := msg.String()
	switch key {
	case "/", "ctrl+f":
		r.openSearch()
		return nil
	case "t":
		if r.tocOffset >= 0 {
			r.tocOffset = -1
		} else {
			r.openTOC()
		}
		return nil
	case "s":
		r.openSessions()
		return nil
	case "i":
		r.openBookInfo()
		return nil
	case "?":
		if r.helpOffset >= 0 {
			r.helpOffset = -1
		} else {
			r.helpOffset = 0
			r.tocOffset = -1
			r.prepareHelpRows()
		}
		return nil
	}
	if r.tocOffset >= 0 {
		return r.tocKey(msg)
	}
	if r.helpOffset >= 0 {
		return r.helpKey(msg)
	}
	if key == "r" {
		return r.restreamCurrentTurn()
	}
	switch key {
	case "n":
		return r.findMatch(r.search.pattern, false, true)
	case "N":
		return r.findMatch(r.search.pattern, true, true)
	}
	if top, ok := historyJump(msg); ok {
		r.historyTop = top
		return nil
	}
	if r.historyTop >= 0 {
		return r.historyKey(msg)
	}
	if key == "ctrl+h" {
		return r.jumpToPage(r.current-1, true)
	}
	switch key {
	case "h", "k":
		return r.reviewAdjacentPage(-1)
	case "j", "l":
		return r.reviewAdjacentPage(1)
	}
	switch msg.Code {
	case tea.KeyDown, tea.KeyRight, tea.KeySpace, tea.KeyPgDown:
		return r.reviewAdjacentPage(1)
	case tea.KeyUp, tea.KeyLeft, tea.KeyPgUp, tea.KeyBackspace:
		return r.reviewAdjacentPage(-1)
	case tea.KeyHome:
		r.historyTop = 0
	case tea.KeyEnter:
		if len(r.pages) == 0 {
			return nil
		}
		if r.revealed < r.pages[r.current].end() || r.streaming {
			r.finishStream()
			r.PersistSession()
			return nil
		}
		return r.jumpToPage(r.current+1, true)
	default:
		for _, key := range msg.Text {
			switch key {
			case '-':
				return r.changeSpeed(-1)
			case '+':
				return r.changeSpeed(1)
			case '=':
				return r.setSpeed(DefaultSpeed)
			}
		}
	}
	return nil
}

// isQuitKey reports whether a keypress is q or Ctrl+C.
func isQuitKey(msg tea.KeyPressMsg) bool {
	return msg.String() == "q"
}

func isInterruptKey(msg tea.KeyPressMsg) bool {
	return msg.String() == "ctrl+c"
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
