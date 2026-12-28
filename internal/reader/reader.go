// Package reader implements the terminal reading session as a Bubble Tea model.
package reader

import (
	"math/rand/v2"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/sessions"
)

// Model is the Bubble Tea model for one reading session. It repaginates
// the book on resize and rewraps archived text to the new width.
type Model struct {
	book epub.Book

	width, height int
	pages         []page
	wrapped       map[int][][]wrappedParagraph
	sectionStarts []int
	sectionWords  []int
	wordEnds      [][]int
	current       int
	pageAnchor    int

	turnAt time.Time
	// revealedAt marks when the page became fully visible. Pace uses this
	// timestamp to exclude streaming time.
	revealedAt time.Time

	revealed        int // Byte offset in the current section.
	streaming       bool
	streamID        int // Identifies the response each pending tick belongs to.
	labelFrame      int
	streamStartedAt time.Time
	streamDuration  time.Duration
	rng             randomSource
	streamTokens    int // Maximum number of simulated tokens in the next release.
	burstBytes      int
	burstTokens     int
	streamJitter    int // Offset of the last release from its nominal timing.
	speed           int

	history         []readingTurn
	seen            textLine // Text already shown in this turn, including before a resize.
	historyLines    []string // Book intro and completed turns at the current width.
	historyTop      int      // -1 follows the live turn.
	streamTop       int      // Holds the viewport steady while the current response streams.
	streamTopValid  bool
	liveCache       *liveTurnCache
	pace            readingPace
	infoOffset      int // -1 hides Book info.
	helpOffset      int // -1 hides the shortcuts panel.
	tocSelected     int
	tocOffset       int // -1 hides the table of contents.
	tocEntries      []tocEntry
	sessionEntries  []sessionEntry
	sessionOffset   int
	sessionSelected int
	sessionError    string
	speedOverlay    bool
	speedOverlayID  uint64
	paperMode       bool
	helpRowsWidth   int
	helpRowsCache   []string
	confirmQuit     bool // Quit confirmation dialog is open.
	quitSelected    bool // Quit has focus instead of Stay.
	search          bookSearch

	session    sessions.State
	restoredAt time.Time

	resizeID uint64
}

type resizeDebounceMsg struct {
	id   uint64
	size tea.WindowSizeMsg
}

type sessionOpenedMsg struct {
	book    epub.Book
	session sessions.State
	err     error
}

// tick schedules msg after delay.
func tick[T tea.Msg](delay time.Duration, msg T) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return msg })
}

// maxCachedWidths bounds the per-width wrapped-paragraph cache; an entry
// is evicted when a new width arrives at capacity.
const maxCachedWidths = 3

// New starts with the session's saved position or the first page when
// the terminal reports its size. A speed outside MinSpeed through
// MaxSpeed selects instant mode.
func New(book epub.Book, session sessions.State, speed int) Model {
	if speed < MinSpeed || speed > MaxSpeed {
		speed = InstantSpeed
	}
	sectionStarts := make([]int, len(book.Sections)+1)
	sectionWords := make([]int, len(book.Sections)+1)
	wordEnds := make([][]int, len(book.Sections))
	for i, section := range book.Sections {
		sectionStarts[i+1] = sectionStarts[i] + len(section.Text)
		wordEnds[i] = slices.Collect(wordEndOffsets(section.Text))
		sectionWords[i+1] = sectionWords[i] + len(wordEnds[i])
	}
	return Model{
		book:          book,
		wrapped:       make(map[int][][]wrappedParagraph),
		rng:           rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		speed:         speed,
		historyTop:    -1,
		liveCache:     &liveTurnCache{},
		infoOffset:    -1,
		helpOffset:    -1,
		tocOffset:     -1,
		sessionOffset: -1,
		paperMode:     session.PaperMode,
		session:       session,
		sectionStarts: sectionStarts,
		sectionWords:  sectionWords,
		wordEnds:      wordEnds,
	}
}

func (Model) Init() tea.Cmd {
	return nil
}

// Update dispatches messages. Resize events after the first pagination
// are debounced: each WindowSizeMsg bumps resizeID and schedules a tick,
// and only the tick matching the latest ID applies the pending size, so
// rapid drags do not reflow repeatedly. The first size applies at once
// because pagination does not exist yet.
func (r Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case sessionOpenedMsg:
		if msg.err != nil {
			r.sessionError = msg.err.Error()
			return r, nil
		}
		if msg.session.BookPath != "" {
			if currentPath, err := sessions.Path(msg.session.BookPath); err != nil || currentPath != msg.session.CachePath {
				r.sessionError = "book has changed since this session was saved"
				return r, nil
			}
		}
		sessions.RememberBook(msg.session.BookPath)
		// Pass the saved speed through unchanged: New normalizes an
		// out-of-range value to instant mode, preserving a saved
		// instant (0) speed instead of falling back to the current one.
		next := New(msg.book, msg.session, msg.session.Speed)
		cmd := next.applyResize(r.width, r.height)
		return next, cmd
	case tea.WindowSizeMsg:
		if len(r.pages) > 0 {
			r.resizeID++
			return r, tick(80*time.Millisecond, resizeDebounceMsg{id: r.resizeID, size: msg})
		}
		cmd := r.applyResize(msg.Width, msg.Height)
		if r.paperMode {
			r.PersistSession()
		}
		return r, cmd
	case resizeDebounceMsg:
		if msg.id == r.resizeID {
			cmd := r.applyResize(msg.size.Width, msg.size.Height)
			return r, cmd
		}
	case streamTickMsg:
		if int(msg) == r.streamID && r.streaming {
			cmd := r.advanceStream()
			return r, cmd
		}
	case labelTickMsg:
		if int(msg) == r.streamID && r.streaming {
			r.labelFrame++
			return r, r.labelTick(labelSpinDelay)
		}
	case speedOverlayMsg:
		if uint64(msg) == r.speedOverlayID && r.speedOverlay {
			r.speedOverlay = false
		}
	case searchResultMsg:
		r.applySearchResult(msg)
	case tea.PasteMsg:
		if r.search.open {
			r.appendSearch(msg.Content)
		}
	case tea.MouseClickMsg:
		if !r.fits() || msg.Button != tea.MouseLeft {
			return r, nil
		}
		if r.confirmQuit {
			if r.quitClick(msg.X-paneMargin, msg.Y) {
				return r, tea.Quit
			}
			return r, nil
		}
		if r.search.open {
			box := r.searchBoxRect()
			x := msg.X - paneMargin
			if box.dismissesOnClick(x, msg.Y) {
				r.closeSearch()
			}
			return r, nil
		}
		if r.sessionOffset >= 0 {
			cmd := r.sessionClick(msg.X-paneMargin, msg.Y)
			return r, cmd
		}
		if r.tocOffset >= 0 {
			cmd := r.tocClick(msg.X-paneMargin, msg.Y)
			return r, cmd
		}
		if r.helpOffset >= 0 {
			r.helpClick(msg.X-paneMargin, msg.Y)
			return r, nil
		}
		if r.infoOffset >= 0 {
			_, viewport := r.bookInfoLayout()
			if viewport.box.dismissesOnClick(msg.X-paneMargin, msg.Y) {
				r.infoOffset = -1
			}
			return r, nil
		}
		if r.clickedBookTitle(msg.X, msg.Y) {
			r.openBookInfo()
		}
		if r.clickedFooterChapter(msg.X, msg.Y) {
			r.openTOC()
		}
		if r.clickedSessionLabel(msg.X, msg.Y) {
			r.openSessions()
		}
	case tea.MouseWheelMsg:
		if r.confirmQuit || r.search.open || !r.fits() {
			return r, nil
		}
		delta := 3
		switch msg.Button {
		case tea.MouseWheelUp:
			delta = -3
		case tea.MouseWheelDown:
		default:
			return r, nil
		}
		switch {
		case r.sessionOffset >= 0:
			r.scrollSessions(delta)
		case r.infoOffset >= 0:
			r.scrollBookInfo(delta)
		case r.tocOffset >= 0:
			r.scrollTOC(delta)
		case r.helpOffset >= 0:
			r.scrollHelp(delta)
		default:
			r.scrollHistory(delta)
		}
	case tea.KeyPressMsg:
		cmd := r.handleKey(msg)
		return r, cmd
	}
	return r, nil
}

// applyResize resizes and restores the scroll positions of open panels.
// It rewraps history when the width changes or the terminal becomes
// large enough to render the reader again.
func (r *Model) applyResize(width, height int) tea.Cmd {
	oldWidth := r.width
	wasFit := r.fits()
	cmd := r.resize(width, height)
	if !r.fits() {
		// The compact view only exposes quit controls.
		r.closeSearch()
		r.infoOffset = -1
		r.sessionOffset = -1
	}
	if r.fits() && (!wasFit || oldWidth != r.width) {
		// Keep a turn selected by the arrow keys aligned after rewrapping.
		pinned := -1
		if r.historyTop >= 0 {
			for i, turn := range r.history {
				if turn.firstRow == r.historyTop {
					pinned = i
					break
				}
			}
		}
		r.layoutHistory()
		if pinned >= 0 {
			r.historyTop = r.history[pinned].firstRow
		}
		if r.streamTopValid {
			r.anchorStreamView()
		}
	}
	if r.fits() && r.historyTop >= 0 {
		r.historyTop, _ = r.historyWindow(len(r.historyLines) + len(r.liveTurnRows()))
	}
	if r.infoOffset >= 0 {
		r.scrollBookInfo(0)
	}
	if r.helpOffset >= 0 {
		r.scrollHelp(0)
	}
	if r.tocOffset >= 0 {
		r.keepTOCSelectionVisible()
	}
	return cmd
}
