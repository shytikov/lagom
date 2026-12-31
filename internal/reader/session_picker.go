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
	m.helpOffset = -1
	m.tocOffset = -1
	m.sessionError = ""
	m.sessionOpening = false
	m.sessionOpenID++
	m.sessionEntries = nil
	m.sessionSelected = 0
	currentID := m.session.SessionID()
	for _, session := range sessions.List() {
		label := fmt.Sprintf("%s · %s", session.ID, session.DisplayName())
		m.sessionEntries = append(m.sessionEntries, sessionEntry{state: session, label: label})
		if session.ID == currentID {
			m.sessionSelected = len(m.sessionEntries) - 1
		}
	}
	m.sessionOffset = 0
	m.keepSessionSelectionVisible()
}

func (m Model) sessionViewport() modalViewport {
	return m.scrollableModal(len(m.sessionEntries) + boolInt(m.sessionError != "") + boolInt(m.sessionOpening))
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (m *Model) keepSessionSelectionVisible() {
	v := m.sessionViewport()
	m.sessionOffset = min(v.lastOffset(), m.sessionSelected, max(m.sessionOffset, m.sessionSelected-v.visible+1))
}

func (m *Model) scrollSessions(delta int) {
	v := m.sessionViewport()
	m.sessionOffset = scrollModalOffset(m.sessionOffset, delta, v.lastOffset())
	if len(m.sessionEntries) > 0 {
		m.sessionSelected = min(max(m.sessionOffset, m.sessionSelected), len(m.sessionEntries)-1, m.sessionOffset+v.visible-1)
	}
}

func (m *Model) sessionsKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.sessionOpening {
		// Key repeat can arrive before books.Open finishes. Starting more loads
		// would let each result replace the reader and replay the saved page.
		if msg.Code == tea.KeyEscape || msg.String() == "x" || msg.String() == "s" {
			m.closeSessions()
		}
		return nil
	}
	v := m.sessionViewport()
	bottom := max(0, len(m.sessionEntries)-1)
	cmd := v.handleKey(msg, &m.sessionSelected, bottom, func() tea.Cmd {
		return m.openSession(m.sessionSelected)
	})
	if m.sessionSelected < 0 {
		m.closeSessions()
	} else if m.sessionOffset >= 0 {
		m.keepSessionSelectionVisible()
	}
	return cmd
}

// closeSessions closes the picker and invalidates any pending open request.
func (m *Model) closeSessions() {
	m.sessionOffset = -1
	m.sessionOpening = false
	m.sessionOpenID++
}

// openSession returns a Bubble Tea command that loads the selected book
// outside the update loop.
func (m *Model) openSession(index int) tea.Cmd {
	if index < 0 || index >= len(m.sessionEntries) {
		return nil
	}
	entry := m.sessionEntries[index]
	m.sessionOpening = true
	m.sessionError = ""
	// The ID makes a late result harmless after Escape or another open request.
	m.sessionOpenID++
	id := m.sessionOpenID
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
		m.sessionError = ""
		return nil
	}
	row := y - box.y - modalBodyRow
	if row < 0 || row >= v.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	index := m.sessionOffset + row
	if index >= len(m.sessionEntries) {
		return nil
	}
	m.sessionSelected = index
	return m.openSession(index)
}

func (m Model) overlaySessions(rows []string) []string {
	v := m.sessionViewport()
	start, end := v.window(m.sessionOffset)
	inner := modalInnerWidth(v.box.width)
	body := make([]string, 0, end-start+1)
	for i, entry := range m.sessionEntries[start:min(end, len(m.sessionEntries))] {
		label := ansi.Truncate(entry.label, inner-2, "…")
		if start+i == m.sessionSelected {
			body = append(body, m.renderPrompt()+label)
		} else {
			body = append(body, strings.Repeat(" ", indentLength)+label)
		}
	}
	if m.sessionError != "" {
		body = append(body, readerDimStyle.Render(ansi.Truncate("Could not open session: "+m.sessionError, inner, "…")))
	}
	if m.sessionOpening {
		body = append(body, readerDimStyle.Render(ansi.Truncate("Opening session…", inner, "…")))
	}
	if len(body) == 0 {
		body = append(body, readerDimStyle.Render("No saved sessions"))
	}
	return v.overlay(rows, "/sessions", body, m.palette())
}
