package reader

import (
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"
)

// resize repaginates at the new size and restores the reading position
// from pageAnchor, the start of the page that was current at the last
// turn. Text already revealed is retained in seen across reflows.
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
		r.turnAt = time.Now()
		if len(r.pages) == 0 {
			return nil
		}
		restored := r.restoreSession(r.pendingRestore)
		r.pendingRestore = nil
		if restored {
			r.anchorStreamView()
			return nil
		}
		return r.startStream(r.instant)
	}
	if wasFit && oldWidth == width && oldHeight == height {
		return nil
	}

	previous := r.pages[r.current]
	incomplete := r.revealed < previous.end()
	r.seen = r.visibleSpan()
	r.pages = r.paginate()
	// Use the last page turn's position so repeated resizes cannot drift backward.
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
	return r.jumpToPage(r.current+delta, r.instant)
}

// jumpToPage archives the current page and reveals the target at the chosen pace.
func (r *Model) jumpToPage(target int, instant bool) tea.Cmd {
	if !r.fits() || target < 0 || target >= len(r.pages) || target == r.current {
		return nil
	}
	incomplete := r.revealed < r.pages[r.current].end()
	if r.streaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now(), incomplete)
	cmd := r.startStream(instant)
	r.PersistSession()
	return cmd
}

// firstPageForSection returns the index of the first page in section,
// or -1 when the section has no pages.
func (r Model) firstPageForSection(section int) int {
	i := sort.Search(len(r.pages), func(i int) bool { return r.pages[i].section >= section })
	if i >= len(r.pages) || r.pages[i].section != section {
		return -1
	}
	return i
}

// turnPage archives the current turn into history and starts the target
// page. Pace is recorded only for forward turns from a finished stream,
// so rewinds and mid-stream skips do not distort the estimate. It also
// snapshots this turn's ETA from the updated pace.
func (r *Model) turnPage(target int, submittedAt time.Time, incomplete bool) {
	// Archive only the text shown before the reader moved on.
	turn := r.currentTurn()
	// Pace counts only time spent with the page fully revealed: the
	// stream's own duration must not read as fast reading.
	from := turn.startedAt
	if !r.revealedAt.IsZero() {
		from = r.revealedAt
	}
	turn.elapsed = submittedAt.Sub(from)
	if target > r.current && !incomplete {
		// Update the cumulative weighted pace before snapshotting this turn's ETA.
		r.pace.record(turn.text, turn.elapsed)
		turn.finishIn = r.projectedFinish(turn)
	}
	r.history = append(r.history, turn)
	r.historyLines = r.archiveTurnRows(r.historyLines, turn)
	r.current = target
	r.turnAt = submittedAt
	r.pageAnchor = r.pages[r.current].start()
	r.resetSeen()
	r.streamTopValid = false
}
