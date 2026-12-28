package reader

import (
	"time"

	"github.com/shytikov/lagom/internal/sessions"
)

// Session snapshots the book identity, speed, theme, and pace. Once pages have
// been laid out, it also records the current section and byte offsets.
func (r Model) Session() sessions.State {
	session := sessions.State{
		Version: sessions.Version, ID: sessions.ID(r.session.CachePath), BookPath: r.session.BookPath,
		BookTitle: r.book.Title, BookAuthor: r.book.Author,
		CachePath: r.session.CachePath,
		Speed:     r.speed, PaperMode: r.paperMode,
		PaceWords: r.pace.words, PaceElapsed: r.pace.elapsed, SavedAt: time.Now(),
	}
	if _, ok := r.currentSection(); !ok {
		return session
	}
	current := r.pages[r.current]
	session.Section = current.section
	session.Anchor = r.pageAnchor
	session.Revealed = r.visibleSpan().end
	return session
}

// PersistSession reports whether it saved the reading position. It returns
// false and a nil error when pagination or a cache path is unavailable.
func (r Model) PersistSession() (bool, error) {
	_, ready := r.currentSection()
	if !ready || r.session.CachePath == "" {
		return false, nil
	}
	err := sessions.Save(r.session.CachePath, r.Session())
	return err == nil, err
}

// restoreSession selects the saved page and restores the reading pace.
// The caller starts revealing that page from its first line.
func (r *Model) restoreSession() {
	session := r.session
	if session.Version != sessions.Version || session.Section < 0 || session.Section >= len(r.book.Sections) {
		return
	}
	index := r.pageContaining(session.Section, session.Anchor)
	if r.pages[index].section != session.Section {
		return
	}
	r.current = index
	text := r.book.Sections[session.Section].Text
	r.pageAnchor = min(max(0, session.Anchor), len(text))
	r.pace = readingPace{words: max(0, session.PaceWords), elapsed: max(0, session.PaceElapsed)}
	r.restoredAt = r.turnAt
}
