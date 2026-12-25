package reader

import (
	"time"
	"unicode/utf8"
)

// Session snapshots the book identity, speed, and pace. Once pages have
// been laid out, it also records the current section and byte offsets.
func (r Model) Session() Session {
	session := Session{
		Version: sessionVersion, ID: SessionID(r.session.CachePath), Book: r.session.Book,
		CachePath: r.session.CachePath,
		Speed:     r.speed,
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

// PersistSession saves the current state when a page and cache path are available.
func (r Model) PersistSession() bool {
	_, ready := r.currentSection()
	return ready && r.session.CachePath != "" && SaveSession(r.session.CachePath, r.Session()) == nil
}

// restoreSession restores the saved position without starting a stream.
// Instant mode reveals the entire page. A fresh session or an invalid
// saved section leaves the caller to start at the first page.
func (r *Model) restoreSession() bool {
	session := r.session
	if session.Version != sessionVersion || session.Section < 0 || session.Section >= len(r.book.Sections) {
		return false
	}
	index := r.pageContaining(session.Section, session.Anchor)
	current := r.pages[index]
	if current.section != session.Section {
		return false
	}
	r.current = index
	text := r.book.Sections[current.section].Text
	r.pageAnchor = min(max(0, session.Anchor), len(text))
	revealed := min(max(session.Revealed, current.start()), len(text))
	for revealed > current.start() && revealed < len(text) && !utf8.RuneStart(text[revealed]) {
		revealed--
	}
	r.revealed = min(revealed, current.end())
	r.resetSeen()
	r.seen.end = revealed
	if r.speed == InstantSpeed || r.revealed == current.end() {
		r.finishStream()
	}
	r.pace = readingPace{words: max(0, session.PaceWords), elapsed: max(0, session.PaceElapsed)}
	r.streamTopValid = false
	r.restoredAt = r.turnAt
	return true
}
