// Package reader implements the terminal reading session as a Bubble Tea model.
package reader

import (
	"math/rand/v2"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/epub"
)

// Model is the Bubble Tea model for one reading session. All state is
// derived from the book plus the terminal size; pagination is rebuilt on
// resize, and history is archived text, not page numbers, so it survives
// reflow.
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
	// revealedAt is when the current page was fully revealed. Pace is
	// measured from here, not from turnAt, so streaming time does not
	// inflate the reading rate.
	revealedAt time.Time

	revealed     int // Byte offset in the current section.
	streaming    bool
	streamID     int // Identifies the response each pending tick belongs to.
	workFrame    int
	rng          randomSource
	streamTokens int // Number of simulated tokens in the next release.
	burstBytes   int
	burstTokens  int
	streamJitter int // Offset of the last release from its nominal timing.
	instant      bool
	speed        int
	tokenRunes   int

	history        []readingTurn
	seen           textLine // Text already shown in this turn, including before a resize.
	historyLines   []string // Book intro and completed turns at the current width.
	historyTop     int      // -1 follows the live turn.
	streamTop      int      // Holds the viewport steady while the current response streams.
	streamTopValid bool
	liveCache      *liveTurnCache
	pace           readingPace
	helpOffset     int // -1 hides the shortcuts panel.
	tocOffset      int // -1 hides the table of contents.
	helpRowsWidth  int
	helpRowsCache  []string
	confirmQuit    bool // Quit confirmation dialog is open.

	pendingRestore *Session // Consumed by the first resize.
	sessionPath    string   // Cache file to write on page turns; "" disables saving.
	bookPath       string   // Absolute path of the book, stamped into saved sessions; "" unknown.

	pendingWidth, pendingHeight int
	resizeID                    uint64
}

type resizeDebounceMsg uint64

// tick schedules msg after delay.
func tick[T tea.Msg](delay time.Duration, msg T) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return msg })
}

// maxCachedWidths bounds the per-width wrapped-paragraph cache; an entry
// is evicted at random when a new width arrives at capacity.
const maxCachedWidths = 3

// New starts with the first page when the terminal reports its size.
func New(book epub.Book, tokenRunes, speed int) Model {
	return newModel(book, tokenRunes, speed, false, nil, "")
}

// NewInstant creates a reader that reveals each page as soon as it is selected.
func NewInstant(book epub.Book, tokenRunes, speed int) Model {
	return newModel(book, tokenRunes, speed, true, nil, "")
}

// NewWithSession starts with the first page, restoring session on the
// first resize when one is supplied. sessionPath, when non-empty, is
// written on every page turn.
func NewWithSession(book epub.Book, tokenRunes, speed int, session *Session, sessionPath string) Model {
	return newModel(book, tokenRunes, speed, false, session, sessionPath)
}

// NewInstantWithSession is NewWithSession for instant mode.
func NewInstantWithSession(book epub.Book, tokenRunes, speed int, session *Session, sessionPath string) Model {
	return newModel(book, tokenRunes, speed, true, session, sessionPath)
}

// WithBookPath records the absolute path of the book being read so
// saved sessions can reopen it by session ID alone.
func (m Model) WithBookPath(path string) Model {
	m.bookPath = path
	return m
}

// newModel precomputes book-wide byte and word offsets so progress and
// pace lookups are binary searches instead of recounts.
func newModel(book epub.Book, tokenRunes, speed int, instant bool, restore *Session, sessionPath string) Model {
	sectionStarts := make([]int, len(book.Sections)+1)
	sectionWords := make([]int, len(book.Sections)+1)
	wordEnds := make([][]int, len(book.Sections))
	for i, section := range book.Sections {
		sectionStarts[i+1] = sectionStarts[i] + len(section.Text)
		wordEnds[i] = wordEndOffsets(section.Text)
		sectionWords[i+1] = sectionWords[i] + len(wordEnds[i])
	}
	return Model{
		book:           book,
		instant:        instant,
		wrapped:        make(map[int][][]wrappedParagraph),
		rng:            rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		speed:          speed,
		tokenRunes:     tokenRunes,
		historyTop:     -1,
		liveCache:      &liveTurnCache{},
		helpOffset:     -1,
		tocOffset:      -1,
		pendingRestore: restore,
		sessionPath:    sessionPath,
		sectionStarts:  sectionStarts,
		sectionWords:   sectionWords,
		wordEnds:       wordEnds,
	}
}

func (Model) Init() tea.Cmd { return nil }

// Update dispatches messages. Resize events after the first pagination
// are debounced: each WindowSizeMsg bumps resizeID and schedules a tick,
// and only the tick matching the latest ID applies the pending size, so
// rapid drags do not reflow repeatedly. The first size applies at once
// because pagination does not exist yet.
func (r Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		if len(r.pages) > 0 {
			r.pendingWidth, r.pendingHeight = msg.Width, msg.Height
			r.resizeID++
			id := r.resizeID
			return r, tick(80*time.Millisecond, resizeDebounceMsg(id))
		}
		cmd := r.applyResize(msg.Width, msg.Height)
		return r, cmd
	case resizeDebounceMsg:
		if uint64(msg) == r.resizeID {
			cmd := r.applyResize(r.pendingWidth, r.pendingHeight)
			return r, cmd
		}
	case streamTickMsg:
		if int(msg) == r.streamID && r.streaming {
			r.workFrame++
			cmd := r.advanceStream()
			return r, cmd
		}
	case tea.MouseClickMsg:
		if r.confirmQuit && msg.Button == tea.MouseLeft {
			if r.quitClick(msg.X-paneMargin, msg.Y) {
				return r, tea.Quit
			}
			return r, nil
		}
		if r.tocOffset >= 0 && msg.Button == tea.MouseLeft {
			return r, r.tocClick(msg.X-paneMargin, msg.Y)
		}
		if r.helpOffset >= 0 && msg.Button == tea.MouseLeft {
			r.helpClick(msg.X-paneMargin, msg.Y)
			return r, nil
		}
	case tea.MouseWheelMsg:
		if r.tocOffset >= 0 {
			if msg.Button == tea.MouseWheelUp {
				r.scrollTOC(-3)
			} else if msg.Button == tea.MouseWheelDown {
				r.scrollTOC(3)
			}
			return r, nil
		}
		if r.helpOffset >= 0 {
			if msg.Button == tea.MouseWheelUp {
				r.scrollHelp(-3)
			} else if msg.Button == tea.MouseWheelDown {
				r.scrollHelp(3)
			}
			return r, nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			r.scrollHistory(-3)
		case tea.MouseWheelDown:
			if r.historyTop >= 0 {
				r.scrollHistory(3)
			} else {
				return r, r.stagePage(1)
			}
		}
	case tea.KeyPressMsg:
		cmd := r.handleKey(msg)
		return r, cmd
	}
	return r, nil
}

// applyResize resizes and restores the scroll positions of open panels.
// The first size (and debounced resizes) share this path; history is
// relaid out only when the width or fit state changed.
func (r *Model) applyResize(width, height int) tea.Cmd {
	oldWidth := r.width
	wasFit := r.fits()
	cmd := r.resize(width, height)
	if r.fits() && (!wasFit || oldWidth != r.width) {
		r.layoutHistory()
		if r.streamTopValid {
			r.anchorStreamView()
		}
	}
	if r.historyTop >= 0 {
		r.scrollHistory(0)
	}
	if r.helpOffset >= 0 {
		r.scrollHelp(0)
	}
	if r.tocOffset >= 0 {
		r.scrollTOC(0)
	}
	return cmd
}
