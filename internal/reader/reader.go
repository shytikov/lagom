// Package reader implements the terminal reading session as a Bubble Tea model.
package reader

import (
	"math/rand/v2"
	"sort"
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

// handleKey routes keys by the topmost panel: quit and help toggle win
// first, then help, history, half-page scroll, and history jumps, then
// the live reader. Enter finishes a stream or flips instantly; Space,
// Down, Right, and j move forward.
func (r *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if r.confirmQuit {
		return r.confirmQuitKey(msg)
	}
	if isQuitKey(msg) {
		r.confirmQuit = true
		return nil
	}
	if msg.String() == "t" {
		if r.tocOffset >= 0 {
			r.tocOffset = -1
		} else {
			r.tocOffset = 0
			r.helpOffset = -1
		}
		return nil
	}
	if msg.String() == "?" {
		if r.helpOffset >= 0 {
			r.helpOffset = -1
		} else {
			r.helpOffset = 0
			r.tocOffset = -1
			if r.fits() {
				r.prepareHelpRows()
			}
		}
		return nil
	}
	if r.tocOffset >= 0 {
		return r.tocKey(msg)
	}
	if r.helpOffset >= 0 {
		return r.helpKey(msg)
	}
	if r.historyTop >= 0 {
		return r.historyKey(msg)
	}
	if delta, ok := halfPageScroll(msg, r.transcriptHeight()); ok {
		r.scrollHistory(delta)
		return nil
	}
	if top, ok := historyJump(msg); ok {
		r.historyTop = top
		return nil
	}
	if msg.String() == "ctrl+h" {
		r.quickTurn(-1)
		return nil
	}
	switch msg.Code {
	case tea.KeyDown, tea.KeySpace, tea.KeyPgDown, tea.KeyRight:
		return r.stagePage(1)
	case tea.KeyUp, tea.KeyLeft:
		return r.stagePage(-1)
	case tea.KeyPgUp:
		r.scrollHistory(-r.transcriptHeight())
	case tea.KeyHome:
		r.scrollHistory(-len(r.historyLines))
	case tea.KeyEnter:
		if r.streaming {
			r.finishStream()
		} else {
			r.quickTurn(1)
		}
	case tea.KeyBackspace:
		r.quickTurn(-1)
	default:
		for _, key := range msg.Text {
			switch key {
			case 'j':
				return r.stagePage(1)
			case 'k':
				return r.stagePage(-1)
			case '-':
				r.changeSpeed(-1)
			case '+', '=':
				r.changeSpeed(1)
			}
		}
	}
	return nil
}

// isQuitKey reports q or Ctrl+C. Paste events are excluded so pasted
// text containing q does not quit.
func isQuitKey(msg tea.KeyPressMsg) bool {
	return msg.String() == "q" || msg.String() == "ctrl+c"
}

// halfPageScroll maps Ctrl+u and Ctrl+d to a half-screen scroll delta.
func halfPageScroll(msg tea.KeyPressMsg, height int) (int, bool) {
	delta := max(1, height/2)
	switch msg.String() {
	case "ctrl+u":
		return -delta, true
	case "ctrl+d":
		return delta, true
	default:
		return 0, false
	}
}

// historyJump maps h and g to the top of history and G to the bottom.
// The bottom value is -1, which is the sentinel for following the live turn.
func historyJump(msg tea.KeyPressMsg) (int, bool) {
	switch msg.Text {
	case "h", "g":
		return 0, true
	case "G":
		return -1, true
	default:
		return 0, false
	}
}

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

// pageContaining returns the index of the page holding anchor in
// section: the last page starting at or before anchor, or the first
// page when anchor precedes every page in the section. The caller
// must have paginated at least once.
func (r Model) pageContaining(section, anchor int) int {
	next := sort.Search(len(r.pages), func(i int) bool {
		candidate := r.pages[i]
		return candidate.section > section ||
			(candidate.section == section && candidate.start() > anchor)
	})
	return max(0, next-1)
}

// currentSection returns the section index of the current page, or
// false before pagination or when the page's section is out of range.
func (r Model) currentSection() (int, bool) {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return 0, false
	}
	section := r.pages[r.current].section
	if section < 0 || section >= len(r.book.Sections) {
		return 0, false
	}
	return section, true
}

// percentOf converts a read/total byte count to a whole percentage,
// returning 0 when nothing has been read or the total is empty.
func percentOf(read, total int) int {
	if read <= 0 || total <= 0 {
		return 0
	}
	return int(int64(read) * 100 / int64(total))
}

// projectedFinish estimates the time left in the turn's chapter
// (section) from the cumulative pace, returning 0 when no pace sample
// exists yet. Words in earlier sections do not count: the receipt is
// about finishing the current chapter, not the book.
func (r Model) projectedFinish(turn readingTurn) time.Duration {
	wpm := r.pace.wordsPerMinute()
	if wpm == 0 || turn.section < 0 || turn.section >= len(r.book.Sections) {
		return 0
	}
	section := r.book.Sections[turn.section].Text
	read := r.wordCountAt(turn.section, turnEnd(section, turn))
	remaining := max(0, r.sectionWords[turn.section+1]-r.sectionWords[turn.section]-read)
	return time.Duration(float64(time.Minute) * float64(remaining) / float64(wpm))
}

// paginate returns pages for the current response width and height,
// reusing wrapped paragraphs cached by width. Only the expensive wrap
// step is cached; page packing is cheap and height-dependent.
func (r *Model) paginate() []page {
	width := r.responseWidth()
	wrapped, ok := r.wrapped[width]
	if !ok {
		if len(r.wrapped) >= maxCachedWidths {
			for cachedWidth := range r.wrapped {
				delete(r.wrapped, cachedWidth)
				break
			}
		}
		wrapped = wrapParagraphs(r.book.Sections, width)
		r.wrapped[width] = wrapped
	}
	return paginateWrapped(wrapped, r.responseHeight(), r.wordCountRange)
}

// wordCountAt counts words whose end offset is at or before end.
func (r Model) wordCountAt(section, end int) int {
	ends := r.wordEnds[section]
	return sort.Search(len(ends), func(i int) bool { return ends[i] > end })
}

// resetSeen marks the current page anchor as the only seen text.
func (r *Model) resetSeen() { r.seen = textLine{start: r.pageAnchor, end: r.pageAnchor} }

// turnEnd is the byte offset just after a turn's archived text,
// clamped to its section.
func turnEnd(sectionText string, turn readingTurn) int {
	return min(len(sectionText), turn.start+len(turn.text))
}

// wordCountRange counts words in the half-open byte range [start, end).
func (r Model) wordCountRange(section, start, end int) int {
	return r.wordCountAt(section, end) - r.wordCountAt(section, start)
}

// chapterPercent is the percentage of the current section (chapter)
// revealed so far. It returns 0 before pagination.
func (r Model) chapterPercent() int {
	section, ok := r.currentSection()
	if !ok {
		return 0
	}
	return percentOf(r.revealed, len(r.book.Sections[section].Text))
}

// readingPercent is the percentage of book text revealed so far, using
// the book-wide byte offset so it is stable across resizes.
func (r Model) readingPercent() int {
	section, ok := r.currentSection()
	if !ok {
		return 0
	}
	return percentOf(r.sectionStarts[section]+r.revealed, r.sectionStarts[len(r.book.Sections)])
}
