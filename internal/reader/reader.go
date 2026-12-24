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
	tocEntries     []tocEntry
	helpRowsWidth  int
	helpRowsCache  []string
	confirmQuit    bool // Quit confirmation dialog is open.
	search         bookSearch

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

// Config carries the construction inputs for a reader. It is consumed
// once by New; mutable runtime state such as the current speed stays
// on Model, and Restore is a one-shot snapshot consumed on first resize.
// Zero Speed and TokenRunes select the defaults.
type Config struct {
	Book        epub.Book
	BookPath    string   // Absolute path, stamped into saved sessions; "" unknown.
	TokenRunes  int      // Average target runes per text token.
	Speed       int      // Starting streaming speed, in tokens per second.
	Instant     bool     // Reveal each page as soon as it is selected.
	Restore     *Session // Saved position to restore on first resize; nil starts at the first page.
	SessionPath string   // Cache file written on page turns; "" disables saving.
}

// New starts with the first page when the terminal reports its size.
// It precomputes book-wide byte and word offsets so progress and pace
// lookups are binary searches instead of recounts.
func New(cfg Config) Model {
	if cfg.TokenRunes == 0 {
		cfg.TokenRunes = DefaultTokenRunes
	}
	if cfg.Speed == 0 {
		cfg.Speed = DefaultSpeed
	}
	book := cfg.Book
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
		instant:        cfg.Instant,
		wrapped:        make(map[int][][]wrappedParagraph),
		rng:            rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		speed:          cfg.Speed,
		tokenRunes:     cfg.TokenRunes,
		historyTop:     -1,
		liveCache:      &liveTurnCache{},
		helpOffset:     -1,
		tocOffset:      -1,
		pendingRestore: cfg.Restore,
		sessionPath:    cfg.SessionPath,
		bookPath:       cfg.BookPath,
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
			if box.isClose(x, msg.Y) || !box.contains(x, msg.Y) {
				r.closeSearch()
			}
			return r, nil
		}
		if r.tocOffset >= 0 {
			cmd := r.tocClick(msg.X-paneMargin, msg.Y)
			return r, cmd
		}
		if r.helpOffset >= 0 {
			r.helpClick(msg.X-paneMargin, msg.Y)
			return r, nil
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
		case r.tocOffset >= 0:
			r.scrollTOC(delta)
		case r.helpOffset >= 0:
			r.scrollHelp(delta)
		case delta < 0 || r.historyTop >= 0:
			r.scrollHistory(delta)
		default:
			cmd := r.stagePage(1)
			return r, cmd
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
	if !r.fits() {
		r.cancelSearch()
	}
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
