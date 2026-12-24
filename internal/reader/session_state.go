package reader

import "time"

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
	session.Anchor = current.start()
	session.Revealed = min(max(r.revealed, current.start()), current.end())
	return session
}

// saveSession persists the current position when the model was created
// with a session path. Write failures are ignored: the session is a
// convenience, never a reason to disturb reading.
func (r *Model) saveSession() {
	if r.sessionPath != "" {
		_ = SaveSession(r.sessionPath, r.Session())
	}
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
	r.current = r.pageContaining(session.Section, session.Anchor)
	current := r.pages[r.current]
	r.pageAnchor = current.start()
	r.revealed = min(max(session.Revealed, current.start()), current.end())
	r.resetSeen()
	r.streaming = false
	r.pace = readingPace{words: max(0, session.PaceWords), elapsed: max(0, session.PaceElapsed)}
	r.streamTopValid = false
	return true
}
