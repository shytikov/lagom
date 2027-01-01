package reader

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// resize repaginates at the new size and keeps the page containing the
// reading anchor. The seen span preserves revealed text across reflows.
func (m *Model) resize(width, height int) tea.Cmd {
	oldWidth := m.width
	wasFit := m.fits()
	oldHeight := m.height
	m.width, m.height = width, height
	if !m.fits() {
		return nil
	}
	if len(m.pages) == 0 {
		m.pages = m.paginate()
		m.layoutTOC()
		m.turnAt = time.Now()
		if len(m.pages) == 0 {
			return nil
		}
		m.current = m.pageContaining(m.book.StartSection, 0)
		m.pageAnchor = m.pages[m.current].start()
		m.restoreSession()
		return m.startStream(false)
	}
	if wasFit && oldWidth == width && oldHeight == height {
		return nil
	}

	previous := m.pages[m.current]
	incomplete := m.revealed < previous.end()
	m.seen = m.visibleSpan()
	m.pages = m.paginate()
	m.layoutTOC()
	// Use the existing anchor so repeated resizes preserve the original position.
	m.current = m.pageContaining(previous.section, m.pageAnchor)
	current := m.pages[m.current]
	m.revealed = min(max(m.seen.end, current.start()), current.end())
	switch {
	case m.streaming && m.revealed < current.end():
		m.planStreamBurst()
	case m.streaming || (!incomplete && m.revealed < current.end()):
		// A complete old page stays complete if a wider layout adds lines.
		m.finishStream()
	}
	m.anchorStreamView()
	return nil
}

// stagePage turns to the next or previous page by delta.
func (m *Model) stagePage(delta int) tea.Cmd {
	return m.jumpToPage(m.current+delta, false)
}

// jumpToPage archives the current page and reveals the target at the chosen pace.
func (m *Model) jumpToPage(target int, revealImmediately bool) tea.Cmd {
	if !m.fits() || target < 0 || target >= len(m.pages) || target == m.current {
		return nil
	}
	incomplete := m.revealed < m.pages[m.current].end()
	if m.streaming {
		m.finishStream()
	}
	m.turnPage(target, time.Now(), incomplete)
	cmd := m.startStream(revealImmediately)
	m.PersistSession()
	return cmd
}

// restreamCurrentTurn starts the live turn again from its first line.
func (m *Model) restreamCurrentTurn() tea.Cmd {
	if !m.fits() || m.current < 0 || m.current >= len(m.pages) {
		return nil
	}
	m.historyTop = -1
	m.selectPage(m.current, time.Now())
	cmd := m.startStream(false)
	m.PersistSession()
	return cmd
}

// rewindTranscript starts a new transcript so later passages stay in book order.
func (m *Model) rewindTranscript(target int) tea.Cmd {
	if target < 0 {
		return nil
	}
	m.overlays.search.stop()
	m.history = nil
	m.historyTop = -1
	m.restoredAt = time.Time{}
	m.layoutHistory()
	m.selectPage(target, time.Now())
	cmd := m.startStream(false)
	m.PersistSession()
	return cmd
}

// turnPage archives the current turn and selects the target page. A
// completed forward turn updates the reading pace and its book ETA.
// Search jumps and skips can opt out through skipPace.
func (m *Model) turnPage(target int, submittedAt time.Time, skipPace bool) {
	m.overlays.search.stop()
	turn := m.currentTurn()
	// Measure time from full reveal when that timestamp is available.
	from := turn.startedAt
	if !m.revealedAt.IsZero() {
		from = m.revealedAt
	}
	turn.elapsed = submittedAt.Sub(from)
	if target > m.current && !skipPace {
		// Update the cumulative weighted pace before snapshotting this turn's ETA.
		m.pace.record(turn.text, turn.elapsed)
		turn.finishChapterIn = m.projectedChapterFinish(turn)
		turn.finishBookIn = m.projectedFinish(turn)
	}
	m.archiveTurnRows(&turn)
	m.history = append(m.history, turn)
	m.selectPage(target, submittedAt)
}

// selectPage establishes the new turn's page anchor and clears the seen
// text and pinned stream viewport from the previous page.
func (m *Model) selectPage(target int, startedAt time.Time) {
	m.current = target
	m.turnAt = startedAt
	m.pageAnchor = m.pages[m.current].start()
	m.resetSeen()
	m.streamTopValid = false
}

// resetSeen starts the seen span at the first line of the current page.
func (m *Model) resetSeen() {
	start := m.pages[m.current].start()
	m.seen = textLine{start: start, end: start}
}
