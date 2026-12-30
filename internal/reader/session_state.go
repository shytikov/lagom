package reader

import (
	"time"

	"github.com/shytikov/lagom/internal/sessions"
)

// Session snapshots the book identity, speed, theme, and pace. Once pages have
// been laid out, it also records the current section and byte offsets.
func (m Model) Session() sessions.State {
	session := sessions.State{
		Version: sessions.Version, ID: m.session.SessionID(), BookPath: m.session.BookPath,
		BookLabel: m.book.Label(),
		CachePath: m.session.CachePath,
		Speed:     m.speed, PaperMode: m.paperMode,
		PaceWords: m.pace.words, PaceElapsed: m.pace.elapsed, SavedAt: time.Now(),
	}
	if section, anchor, ok := m.reviewedPosition(); ok {
		session.Section = section
		session.Anchor = anchor
		session.Revealed = anchor
		return session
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

// reviewedPosition returns the archived passage at the top of the transcript
// when the reader is reviewing history instead of following the live turn.
func (m Model) reviewedPosition() (section, anchor int, ok bool) {
	if m.historyTop < 0 || m.historyTop >= len(m.historyLines) {
		return 0, 0, false
	}

	// Persist the turn at the viewport's top row so reopening returns to what
	// the reader was reviewing, even when the live page is much farther ahead.
	selected := -1
	for i, turn := range m.history {
		if turn.firstRow < 0 || turn.text == "" {
			continue
		}
		if selected < 0 || turn.firstRow <= m.historyTop {
			selected = i
		}
		if turn.firstRow > m.historyTop {
			break
		}
	}
	if selected < 0 {
		return 0, 0, false
	}

	turn := m.history[selected]
	if len(turn.rowStarts) == 0 {
		return turn.section, turn.start, true
	}
	if m.historyTop < turn.firstRow {
		return turn.section, turn.rowStarts[0], true
	}
	lineIndex := m.historyTop - turn.firstRow
	if lineIndex >= len(turn.rowStarts) {
		lineIndex = len(turn.rowStarts) - 1
	}
	// rowStarts maps each wrapped transcript row back to its source byte offset.
	// The viewport can start on the turn's ETA receipt after its text rows.
	return turn.section, turn.rowStarts[lineIndex], true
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
// The caller replays from the page start to rebuild transcript history in
// order; resuming at Revealed would leave the transcript missing earlier text.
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
