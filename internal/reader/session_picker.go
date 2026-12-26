package reader

import (
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/sessions"
)

type sessionEntry struct {
	state sessions.State
	label string
}

func (r *Model) openSessions() {
	r.PersistSession()
	r.helpOffset = -1
	r.tocOffset = -1
	r.sessionError = ""
	r.sessionEntries = nil
	r.sessionSelected = 0
	currentID := r.session.ID
	if currentID == "" {
		currentID = sessions.ID(r.session.CachePath)
	}
	for _, session := range sessions.List() {
		name := filepath.Base(session.Book)
		if name == "." || name == "" {
			name = "Unknown book"
		}
		if book, err := epub.Open(session.Book); err == nil {
			if book.Title != "" {
				name = book.Title
			}
			if book.Author != "" {
				name += " · " + book.Author
			}
		}
		label := fmt.Sprintf("%s · %s", session.ID, name)
		r.sessionEntries = append(r.sessionEntries, sessionEntry{state: session, label: label})
		if session.ID == currentID {
			r.sessionSelected = len(r.sessionEntries) - 1
		}
	}
	r.sessionOffset = 0
	r.keepSessionSelectionVisible()
}

func (r Model) sessionViewport() modalViewport {
	return r.scrollableModal(len(r.sessionEntries) + boolInt(r.sessionError != ""))
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (r *Model) keepSessionSelectionVisible() {
	v := r.sessionViewport()
	r.sessionOffset = min(v.lastOffset(), r.sessionSelected, max(r.sessionOffset, r.sessionSelected-v.visible+1))
}

func (r *Model) scrollSessions(delta int) {
	v := r.sessionViewport()
	r.sessionOffset = scrollModalOffset(r.sessionOffset, delta, v.lastOffset())
	if len(r.sessionEntries) > 0 {
		r.sessionSelected = min(max(r.sessionOffset, r.sessionSelected), len(r.sessionEntries)-1, r.sessionOffset+v.visible-1)
	}
}

func (r *Model) sessionsKey(msg tea.KeyPressMsg) tea.Cmd {
	v := r.sessionViewport()
	bottom := max(0, len(r.sessionEntries)-1)
	cmd := v.handleKey(msg, &r.sessionSelected, bottom, func() tea.Cmd {
		return r.openSession(r.sessionSelected)
	})
	if r.sessionSelected < 0 {
		r.sessionOffset = -1
	} else if r.sessionOffset >= 0 {
		r.keepSessionSelectionVisible()
	}
	return cmd
}

func (r *Model) openSession(index int) tea.Cmd {
	if index < 0 || index >= len(r.sessionEntries) {
		return nil
	}
	entry := r.sessionEntries[index]
	return func() tea.Msg {
		book, err := epub.Open(entry.state.Book)
		return sessionOpenedMsg{book: book, session: entry.state, err: err}
	}
}

func (r *Model) sessionClick(x, y int) tea.Cmd {
	v := r.sessionViewport()
	box := v.box
	if box.dismissesOnClick(x, y) {
		r.sessionOffset = -1
		r.sessionError = ""
		return nil
	}
	row := y - box.y - modalBodyRow
	if row < 0 || row >= v.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	index := r.sessionOffset + row
	if index >= len(r.sessionEntries) {
		return nil
	}
	r.sessionSelected = index
	return r.openSession(index)
}

func (r Model) overlaySessions(rows []string) []string {
	v := r.sessionViewport()
	start, end := v.window(r.sessionOffset)
	inner := modalInnerWidth(v.box.width)
	body := make([]string, 0, end-start+1)
	for i, entry := range r.sessionEntries[start:min(end, len(r.sessionEntries))] {
		label := ansi.Truncate(entry.label, inner-2, "…")
		if start+i == r.sessionSelected {
			body = append(body, accent.Render("❯ "+label))
		} else {
			body = append(body, "  "+label)
		}
	}
	if r.sessionError != "" {
		body = append(body, dim.Render(ansi.Truncate("Could not open session: "+r.sessionError, inner, "…")))
	}
	if len(body) == 0 {
		body = append(body, dim.Render("No saved sessions"))
	}
	return v.overlay(rows, "Sessions", body)
}
