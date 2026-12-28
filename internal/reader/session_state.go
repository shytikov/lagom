package reader

import (
	"time"

	"github.com/shytikov/lagom/internal/sessions"
)

// Session snapshots the book identity, speed, theme, and pace. Once pages have
// been laid out, it also records the current section and byte offsets.
func (m Model) Session() sessions.State {
	session := sessions.State{
		Version: sessions.Version, ID: sessions.ID(m.session.CachePath), BookPath: m.session.BookPath,
		BookTitle: m.book.Title, BookAuthor: m.book.Author,
		CachePath: m.session.CachePath,
		Speed:     m.speed, PaperMode: m.paperMode,
		PaceWords: m.pace.words, PaceElapsed: m.pace.elapsed, SavedAt: time.Now(),
	}
	if _, ok := m.currentSection(); !ok {
		return session
	}
	current := m.pages[m.current]
	session.Section = current.section
	session.Anchor = m.pageAnchor
	session.Revealed = m.visibleSpan().end
	return session
}

// PersistSession reports whether it saved the reading position. It returns
// false and a nil error when pagination or a cache path is unavailable.
func (m Model) PersistSession() (bool, error) {
	_, ready := m.currentSection()
	if !ready || m.session.CachePath == "" {
		return false, nil
	}
	err := sessions.Save(m.session.CachePath, m.Session())
	return err == nil, err
}

// restoreSession selects the saved page and restores the reading pace.
// The caller starts revealing that page from its first line.
func (m *Model) restoreSession() {
	session := m.session
	if session.Version != sessions.Version || session.Section < 0 || session.Section >= len(m.book.Sections) {
		return
	}
	index := m.pageContaining(session.Section, session.Anchor)
	if m.pages[index].section != session.Section {
		return
	}
	m.current = index
	text := m.book.Sections[session.Section].Text
	m.pageAnchor = min(max(0, session.Anchor), len(text))
	m.pace = readingPace{words: max(0, session.PaceWords), elapsed: max(0, session.PaceElapsed)}
	m.restoredAt = m.turnAt
}
