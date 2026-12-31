package reader

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/books"
	"github.com/shytikov/lagom/internal/sessions"
)

type sessionEntry struct {
	state sessions.State
	label string
}

// openSessions saves the current position, loads the saved-session list,
// and selects the current session when it is present.
func (m *Model) openSessions() {
	// Persist before listing: choosing another book replaces this model, and the
	// old book must keep the position the reader had before opening the picker.
	m.PersistSession()
	m.closePanels()
	m.overlays.picker.err = ""
	m.overlays.picker.opening = false
	m.overlays.picker.openID++
	m.overlays.picker.entries = nil
	m.overlays.picker.selected = 0
	currentID := m.session.SessionID()
	for _, session := range sessions.List() {
		label := fmt.Sprintf("%s · %s", session.ID, session.DisplayName())
		m.overlays.picker.entries = append(m.overlays.picker.entries, sessionEntry{state: session, label: label})
		if session.ID == currentID {
			m.overlays.picker.selected = len(m.overlays.picker.entries) - 1
		}
	}
	m.overlays.picker.offset = 0
	m.keepSessionSelectionVisible()
}

func (m Model) sessionViewport() overlayViewport {
	rows := len(m.overlays.picker.entries)
	if m.overlays.picker.err != "" {
		rows++
	}
	return m.scrollableOverlay(rows)
}

func (m *Model) keepSessionSelectionVisible() {
	v := m.sessionViewport()
	m.overlays.picker.offset = v.offsetForSelection(m.overlays.picker.offset, m.overlays.picker.selected)
}

func (m *Model) scrollSessions(delta int) {
	v := m.sessionViewport()
	m.overlays.picker.offset = scrollOverlayOffset(m.overlays.picker.offset, delta, v.lastOffset())
	if len(m.overlays.picker.entries) > 0 {
		m.overlays.picker.selected = min(max(m.overlays.picker.offset, m.overlays.picker.selected), len(m.overlays.picker.entries)-1, m.overlays.picker.offset+v.visible-1)
	}
}

func (m *Model) sessionsKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.overlays.picker.opening {
		// Key repeat can arrive before books.Open finishes. Starting more loads
		// would let each result replace the reader and replay the saved page.
		if msg.Code == tea.KeyEscape || msg.String() == "x" || msg.String() == "s" {
			m.closeSessions()
		}
		return nil
	}
	v := m.sessionViewport()
	bottom := max(0, len(m.overlays.picker.entries)-1)
	cmd := v.handleKey(msg, &m.overlays.picker.selected, bottom, func() tea.Cmd {
		return m.openSession(m.overlays.picker.selected)
	})
	if m.overlays.picker.selected < 0 {
		m.closeSessions()
	} else if m.overlays.picker.offset >= 0 {
		m.keepSessionSelectionVisible()
	}
	return cmd
}

// closeSessions closes the picker and invalidates any pending open request.
func (m *Model) closeSessions() {
	m.overlays.picker.offset = -1
	m.overlays.picker.opening = false
	m.overlays.picker.openID++
}

// openSession returns a Bubble Tea command that loads the selected book
// outside the update loop.
func (m *Model) openSession(index int) tea.Cmd {
	if index < 0 || index >= len(m.overlays.picker.entries) {
		return nil
	}
	entry := m.overlays.picker.entries[index]
	m.overlays.picker.opening = true
	m.overlays.picker.err = ""
	// The ID makes a late result harmless after Escape or another open request.
	m.overlays.picker.openID++
	id := m.overlays.picker.openID
	return func() tea.Msg {
		book, err := books.Open(entry.state.BookPath)
		return sessionOpenedMsg{id: id, book: book, session: entry.state, err: err}
	}
}

// sessionClick closes the panel on an outside or close-button click and
// loads the visible session row that was selected.
func (m *Model) sessionClick(x, y int) tea.Cmd {
	v := m.sessionViewport()
	box := v.box
	if box.dismissesOnClick(x, y) {
		m.closeSessions()
		m.overlays.picker.err = ""
		return nil
	}
	row := y - box.y - overlayBodyRow
	if row < 0 || row >= v.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	index := m.overlays.picker.offset + row
	if index >= len(m.overlays.picker.entries) {
		return nil
	}
	m.overlays.picker.selected = index
	return m.openSession(index)
}

func (m Model) overlaySessions(rows []string) []string {
	v := m.sessionViewport()
	start, end := v.window(m.overlays.picker.offset)
	inner := overlayInnerWidth(v.box.width)
	body := make([]string, 0, end-start+1)
	for i, entry := range m.overlays.picker.entries[start:min(end, len(m.overlays.picker.entries))] {
		label := ansi.Truncate(entry.label, inner-2, "…")
		if start+i == m.overlays.picker.selected {
			body = append(body, m.renderPrompt()+label)
		} else {
			body = append(body, strings.Repeat(" ", indentLength)+label)
		}
	}
	if m.overlays.picker.err != "" {
		body = append(body, readerDimStyle.Render(ansi.Truncate("Could not open session: "+m.overlays.picker.err, inner, "…")))
	}
	if len(body) == 0 {
		body = append(body, readerDimStyle.Render("No saved sessions"))
	}
	return v.overlay(rows, body, m.palette())
}
