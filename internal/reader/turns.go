package reader

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// resize repaginates at the new size and keeps the page containing the
// reading anchor. The seen span preserves revealed text across reflows.
func (r *Model) resize(width, height int) tea.Cmd {
	oldWidth := r.width
	wasFit := r.fits()
	oldHeight := r.height
	r.width, r.height = width, height
	if !r.fits() {
		return nil
	}
	if len(r.pages) == 0 {
		r.pages = r.paginate()
		r.layoutTOC()
		r.turnAt = time.Now()
		if len(r.pages) == 0 {
			return nil
		}
		r.current = r.pageContaining(r.book.StartSection, 0)
		r.pageAnchor = r.pages[r.current].start()
		r.restoreSession()
		return r.startStream(false)
	}
	if wasFit && oldWidth == width && oldHeight == height {
		return nil
	}

	previous := r.pages[r.current]
	incomplete := r.revealed < previous.end()
	r.seen = r.visibleSpan()
	r.pages = r.paginate()
	r.layoutTOC()
	// Use the existing anchor so repeated resizes preserve the original position.
	r.current = r.pageContaining(previous.section, r.pageAnchor)
	current := r.pages[r.current]
	r.revealed = min(max(r.seen.end, current.start()), current.end())
	switch {
	case r.streaming && r.revealed < current.end():
		r.planStreamBurst()
	case r.streaming || (!incomplete && r.revealed < current.end()):
		r.finishStream()
	}
	r.anchorStreamView()
	return nil
}

// stagePage turns to the next or previous page by delta.
func (r *Model) stagePage(delta int) tea.Cmd {
	return r.jumpToPage(r.current+delta, false)
}

// jumpToPage archives the current page and reveals the target at the chosen pace.
func (r *Model) jumpToPage(target int, revealImmediately bool) tea.Cmd {
	if !r.fits() || target < 0 || target >= len(r.pages) || target == r.current {
		return nil
	}
	incomplete := r.revealed < r.pages[r.current].end()
	if r.streaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now(), incomplete)
	cmd := r.startStream(revealImmediately)
	r.PersistSession()
	return cmd
}

// restreamCurrentTurn starts the live turn again from its first line.
func (r *Model) restreamCurrentTurn() tea.Cmd {
	if !r.fits() || r.current < 0 || r.current >= len(r.pages) {
		return nil
	}
	r.historyTop = -1
	r.selectPage(r.current, time.Now())
	cmd := r.startStream(false)
	r.PersistSession()
	return cmd
}

// rewindTranscript starts a new transcript so later passages stay in book order.
func (r *Model) rewindTranscript(target int) tea.Cmd {
	if target < 0 {
		return nil
	}
	r.cancelSearch()
	r.history = nil
	r.historyTop = -1
	r.restoredAt = time.Time{}
	r.layoutHistory()
	r.selectPage(target, time.Now())
	cmd := r.startStream(false)
	r.PersistSession()
	return cmd
}

// turnPage archives the current turn and selects the target page. A
// completed forward turn updates the reading pace and its book ETA.
// Search jumps and skips can opt out through skipPace.
func (r *Model) turnPage(target int, submittedAt time.Time, skipPace bool) {
	r.cancelSearch()
	turn := r.currentTurn()
	// Measure time from full reveal when that timestamp is available.
	from := turn.startedAt
	if !r.revealedAt.IsZero() {
		from = r.revealedAt
	}
	turn.elapsed = submittedAt.Sub(from)
	if target > r.current && !skipPace {
		// Update the cumulative weighted pace before snapshotting this turn's ETA.
		r.pace.record(turn.text, turn.elapsed)
		turn.finishIn = r.projectedFinish(turn)
	}
	r.archiveTurnRows(&turn)
	r.history = append(r.history, turn)
	r.selectPage(target, submittedAt)
}

func (r *Model) selectPage(target int, startedAt time.Time) {
	r.current = target
	r.turnAt = startedAt
	r.pageAnchor = r.pages[r.current].start()
	r.resetSeen()
	r.streamTopValid = false
}
