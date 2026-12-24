package reader

import (
	tea "charm.land/bubbletea/v2"
)

// handleKey routes keys by the topmost panel: quit and help toggle win
// first, then help, history, half-page scroll, and history jumps, then
// the live reader. Enter finishes a stream or flips instantly; Space,
// Down, Right, and j move forward.
func (r *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if r.confirmQuit {
		return r.confirmQuitKey(msg)
	}
	if r.search.open {
		return r.searchKey(msg)
	}
	if isQuitKey(msg) {
		r.confirmQuit = true
		return nil
	}
	if !r.fits() {
		return nil
	}
	if msg.String() == "/" {
		r.openSearch()
		return nil
	}
	if msg.String() == "t" {
		if r.tocOffset >= 0 {
			r.tocOffset = -1
		} else {
			r.tocOffset = 0
			r.helpOffset = -1
		}
		return nil
	}
	if msg.String() == "?" {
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
	switch msg.String() {
	case "n":
		return r.findMatch(r.search.pattern, false, true)
	case "N":
		return r.findMatch(r.search.pattern, true, true)
	}
	if r.historyTop >= 0 {
		return r.historyKey(msg)
	}
	if delta, ok := halfPageScroll(msg, r.transcriptHeight()); ok {
		r.scrollHistory(delta)
		return nil
	}
	if top, ok := historyJump(msg); ok {
		r.historyTop = top
		return nil
	}
	if msg.String() == "ctrl+h" {
		return r.jumpToPage(r.current-1, true)
	}
	switch msg.Code {
	case tea.KeyDown, tea.KeySpace, tea.KeyPgDown, tea.KeyRight:
		return r.stagePage(1)
	case tea.KeyUp, tea.KeyLeft:
		return r.stagePage(-1)
	case tea.KeyPgUp:
		r.scrollHistory(-r.transcriptHeight())
	case tea.KeyHome:
		r.scrollHistory(-len(r.historyLines))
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
	case tea.KeyBackspace:
		return r.jumpToPage(r.current-1, true)
	default:
		for _, key := range msg.Text {
			switch key {
			case 'j':
				return r.stagePage(1)
			case 'k':
				return r.stagePage(-1)
			case '-':
				r.changeSpeed(-1)
			case '+', '=':
				r.changeSpeed(1)
			}
		}
	}
	return nil
}

// isQuitKey reports q or Ctrl+C. Paste events are excluded so pasted
// text containing q does not quit.
func isQuitKey(msg tea.KeyPressMsg) bool {
	return msg.String() == "q" || msg.String() == "ctrl+c"
}

// halfPageScroll maps Ctrl+u and Ctrl+d to a half-screen scroll delta.
func halfPageScroll(msg tea.KeyPressMsg, height int) (int, bool) {
	delta := max(1, height/2)
	switch msg.String() {
	case "ctrl+u":
		return -delta, true
	case "ctrl+d":
		return delta, true
	default:
		return 0, false
	}
}

// historyJump maps h and g to the top of history and G to the bottom.
// The bottom value is -1, which is the sentinel for following the live turn.
func historyJump(msg tea.KeyPressMsg) (int, bool) {
	switch msg.Text {
	case "h", "g":
		return 0, true
	case "G":
		return -1, true
	default:
		return 0, false
	}
}
