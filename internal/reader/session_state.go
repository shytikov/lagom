package reader

import (
	"time"
	"unicode/utf8"
)

// Session snapshots the current reading position for persistence. With
// no pages yet it returns a versioned empty session. It stamps the
// book path and session ID so the saved file can reopen the book by ID.
func (r Model) Session() Session {
	session := Session{
		Version: sessionVersion, ID: SessionID(r.sessionPath), Book: r.bookPath,
		Speed: r.speed, TokenRunes: r.tokenRunes,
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

// PersistSession saves the current position when a page has been laid out.
func (r Model) PersistSession() bool {
	_, ready := r.currentSection()
	return ready && r.sessionPath != "" && SaveSession(r.sessionPath, r.Session()) == nil
}

// restoreSession positions the model at the saved offset, revealing the
// saved text without streaming. It reports false for a session that does
// not fit this book, leaving the caller to start at the first page.
func (r *Model) restoreSession(session *Session) bool {
	if session == nil || session.Version != sessionVersion ||
		session.Section < 0 || session.Section >= len(r.book.Sections) {
		return false
	}
	// A session stamped for a different book must not restore into this one.
	if session.Book != "" && r.bookPath != "" && session.Book != r.bookPath {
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
	return true
}
