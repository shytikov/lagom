package reader

import (
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"
)

// resize repaginates at the new size and restores the reading position
// from pageAnchor, the start of the page that was current at the last
// turn, so repeated resizes cannot drift backward. While streaming, the
// revealed offset is never moved backward.
func (r *Model) resize(width, height int) tea.Cmd {
	oldWidth := r.frameWidth()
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
		if r.restoreSession(r.pendingRestore) {
			r.pendingRestore = nil
			r.anchorStreamView()
			return nil
		}
		r.pendingRestore = nil
		return r.startStream()
	}
	if oldWidth == r.frameWidth() && oldHeight == height {
		return nil
	}

	r.seen = r.visibleSpan()
	section := r.pages[r.current].section
	r.pages = r.paginate()
	// Use the last page turn's position so repeated resizes cannot drift backward.
	r.current = r.pageContaining(section, r.pageAnchor)
	if r.streaming {
		current := r.pages[r.current]
		r.revealed = max(r.revealed, current.start())
		if r.revealed < current.end() {
			r.planStreamBurst()
			r.anchorStreamView()
			return nil
		}
	}
	r.finishStream()
	r.anchorStreamView()
	return nil
}

// quickTurn flips to a page without streaming: it finishes any current
// stream first and reveals the target page in full. Pace is recorded
// only when the stream had already finished, so a mid-stream flip
// does not read as an instant page.
func (r *Model) quickTurn(delta int) {
	target := r.current + delta
	if !r.fits() || target < 0 || target >= len(r.pages) {
		return
	}
	wasStreaming := r.streaming
	if wasStreaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now(), wasStreaming)
	r.finishStream()
	r.anchorStreamView()
	r.saveSession()
}

// stagePage turns to the next or previous page by delta.
func (r *Model) stagePage(delta int) tea.Cmd {
	return r.jumpToPage(r.current + delta)
}

// jumpToPage turns to the page at target and starts streaming it,
// finishing any current stream first. Pace is recorded only when the
// stream had already finished, so a mid-stream flip does not read as
// an instant page.
func (r *Model) jumpToPage(target int) tea.Cmd {
	if !r.fits() || target < 0 || target >= len(r.pages) {
		return nil
	}
	wasStreaming := r.streaming
	if wasStreaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now(), wasStreaming)
	cmd := r.startStream()
	r.saveSession()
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
func (r *Model) turnPage(target int, submittedAt time.Time, wasStreaming bool) {
	// Archive only the text shown before the reader moved on.
	turn := r.currentTurn()
	// Pace counts only time spent with the page fully revealed: the
	// stream's own duration must not read as fast reading.
	from := turn.startedAt
	if !r.revealedAt.IsZero() {
		from = r.revealedAt
	}
	turn.elapsed = submittedAt.Sub(from)
	if target > r.current && !wasStreaming {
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
