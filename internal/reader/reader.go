// Package reader implements the terminal reading session as a Bubble Tea model.
package reader

import (
	"math/rand/v2"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/shytikov/lagom/internal/epub"
)

// Model tracks the current page, simulated response, and session transcript.
type Model struct {
	book epub.Book

	width, height int
	pages         []page
	wrapped       map[int][][]wrappedParagraph
	sectionStarts []int
	sectionWords  []int
	wordEnds      [][]int
	totalWords    int
	current       int
	pageAnchor    int

	turnAt time.Time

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
	helpRowsWidth  int
	helpRowsCache  []string

	pendingWidth, pendingHeight int
	resizeID                    uint64
}

type resizeDebounceMsg uint64

const maxCachedWidths = 3

// New starts with the first page when the terminal reports its size.
func New(book epub.Book, tokenRunes, speed int) Model {
	return newModel(book, tokenRunes, speed, false)
}

// NewInstant creates a reader that reveals each page as soon as it is selected.
func NewInstant(book epub.Book, tokenRunes, speed int) Model {
	return newModel(book, tokenRunes, speed, true)
}

func newModel(book epub.Book, tokenRunes, speed int, instant bool) Model {
	sectionStarts := make([]int, len(book.Sections)+1)
	sectionWords := make([]int, len(book.Sections)+1)
	wordEnds := make([][]int, len(book.Sections))
	for i, section := range book.Sections {
		sectionStarts[i+1] = sectionStarts[i] + len(section.Text)
		wordEnds[i] = wordEndOffsets(section.Text)
		sectionWords[i+1] = sectionWords[i] + len(wordEnds[i])
	}
	return Model{
		book:          book,
		instant:       instant,
		wrapped:       make(map[int][][]wrappedParagraph),
		rng:           rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		speed:         speed,
		tokenRunes:    tokenRunes,
		historyTop:    -1,
		liveCache:     &liveTurnCache{},
		helpOffset:    -1,
		sectionStarts: sectionStarts,
		sectionWords:  sectionWords,
		wordEnds:      wordEnds,
		totalWords:    sectionWords[len(sectionWords)-1],
	}
}

func (Model) Init() tea.Cmd { return nil }

func (r Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		if len(r.pages) > 0 {
			r.pendingWidth, r.pendingHeight = msg.Width, msg.Height
			r.resizeID++
			id := r.resizeID
			return r, tea.Tick(80*time.Millisecond, func(time.Time) tea.Msg { return resizeDebounceMsg(id) })
		}
		oldWidth := r.width
		wasFit := r.fits()
		cmd := r.resize(msg.Width, msg.Height)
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
		return r, cmd
	case resizeDebounceMsg:
		if uint64(msg) == r.resizeID {
			oldWidth := r.width
			wasFit := r.fits()
			cmd := r.resize(r.pendingWidth, r.pendingHeight)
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
			return r, cmd
		}
	case streamTickMsg:
		if int(msg) == r.streamID && r.streaming {
			r.workFrame++
			cmd := r.advanceStream()
			return r, cmd
		}
	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			r.scrollVisiblePanel(-3)
		case tea.MouseButtonWheelDown:
			r.scrollVisiblePanel(3)
		}
	case tea.KeyMsg:
		cmd := r.handleKey(msg)
		return r, cmd
	}
	return r, nil
}

func (r *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if isQuitKey(msg) {
		return tea.Quit
	}
	if msg.Type == tea.KeyRunes && !msg.Paste && string(msg.Runes) == "?" {
		if r.helpOffset >= 0 {
			r.helpOffset = -1
		} else {
			r.helpOffset = 0
			if r.fits() {
				r.prepareHelpRows()
			}
		}
		return nil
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
	switch msg.Type {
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
	case tea.KeyBackspace, tea.KeyCtrlH:
		r.quickTurn(-1)
	case tea.KeyRunes:
		if msg.Paste {
			break
		}
		for _, key := range msg.Runes {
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

func isQuitKey(msg tea.KeyMsg) bool {
	if msg.Type == tea.KeyCtrlC {
		return true
	}
	if msg.Type == tea.KeyRunes && !msg.Paste {
		for _, key := range msg.Runes {
			if key == 'q' {
				return true
			}
		}
	}
	return false
}

func halfPageScroll(msg tea.KeyMsg, height int) (int, bool) {
	delta := max(1, height/2)
	switch msg.Type {
	case tea.KeyCtrlU:
		return -delta, true
	case tea.KeyCtrlD:
		return delta, true
	default:
		return 0, false
	}
}

func historyJump(msg tea.KeyMsg) (int, bool) {
	if msg.Type != tea.KeyRunes || msg.Paste {
		return 0, false
	}
	switch string(msg.Runes) {
	case "h", "g":
		return 0, true
	case "G":
		return -1, true
	default:
		return 0, false
	}
}

func (r *Model) scrollVisiblePanel(delta int) {
	if r.helpOffset >= 0 {
		r.scrollHelp(delta)
	} else {
		r.scrollHistory(delta)
	}
}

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
		return r.startStream()
	}
	if oldWidth == r.frameWidth() && oldHeight == height {
		return nil
	}

	r.seen = r.visibleSpan()
	section := r.pages[r.current].section
	r.pages = r.paginate()
	// Use the last page turn's position so repeated resizes cannot drift backward.
	next := sort.Search(len(r.pages), func(i int) bool {
		candidate := r.pages[i]
		return candidate.section > section ||
			(candidate.section == section && candidate.start() > r.pageAnchor)
	})
	r.current = max(0, next-1)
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

func (r *Model) quickTurn(delta int) {
	target := r.current + delta
	if !r.fits() || target < 0 || target >= len(r.pages) {
		return
	}
	if r.streaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now())
	r.finishStream()
	r.anchorStreamView()
}

func (r *Model) stagePage(delta int) tea.Cmd {
	target := r.current + delta
	if !r.fits() || target < 0 || target >= len(r.pages) {
		return nil
	}
	if r.streaming {
		r.finishStream()
	}
	r.turnPage(target, time.Now())
	return r.startStream()
}

func (r *Model) turnPage(target int, submittedAt time.Time) {
	// Archive only the text shown before the reader moved on.
	turn := r.currentTurn()
	turn.words = countWords(turn.text)
	turn.readPercent = r.progressAtTurn(turn)
	turn.elapsed = submittedAt.Sub(turn.startedAt)
	if target > r.current && !r.streaming {
		// Update the cumulative weighted pace before snapshotting this turn's ETA.
		r.pace.record(turn.text, turn.elapsed)
		turn.finishIn = r.projectedFinish(turn)
	}
	r.history = append(r.history, turn)
	r.historyLines = appendArchivedTurn(r.historyLines, turn, r.frameWidth())
	r.historyLines = appendTurnStats(r.historyLines, turn, r.frameWidth())
	r.current = target
	r.turnAt = submittedAt
	r.pageAnchor = r.pages[r.current].start()
	r.seen = textLine{start: r.pageAnchor, end: r.pageAnchor}
	r.streamTopValid = false
}

func (r Model) progressAtTurn(turn readingTurn) int {
	if turn.section < 0 || turn.section >= len(r.book.Sections) {
		return 0
	}
	total := r.sectionStarts[len(r.book.Sections)]
	if total == 0 {
		return 0
	}
	end := min(len(r.book.Sections[turn.section].Text), turn.start+len(turn.text))
	read := r.sectionStarts[turn.section] + end
	return int(int64(read) * 100 / int64(total))
}

func (r Model) projectedFinish(turn readingTurn) time.Duration {
	wpm := r.pace.wordsPerMinute()
	if wpm == 0 || turn.section < 0 || turn.section >= len(r.book.Sections) {
		return 0
	}
	section := r.book.Sections[turn.section].Text
	end := min(len(section), turn.start+len(turn.text))
	read := r.sectionWords[turn.section] + r.wordCountAt(turn.section, end)
	remaining := max(0, r.totalWords-read)
	return time.Duration(float64(time.Minute) * float64(remaining) / float64(wpm))
}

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

func (r Model) wordCountAt(section, end int) int {
	ends := r.wordEnds[section]
	return sort.Search(len(ends), func(i int) bool { return ends[i] > end })
}

func (r Model) wordCountRange(section, start, end int) int {
	return r.wordCountAt(section, end) - r.wordCountAt(section, start)
}

func (r Model) readingPercent() int {
	if r.current < 0 || r.current >= len(r.pages) || len(r.book.Sections) == 0 {
		return 0
	}
	// Use a book-wide text offset so progress is independent of page count.
	section := r.pages[r.current].section
	read := r.sectionStarts[section] + r.revealed
	total := r.sectionStarts[len(r.book.Sections)]
	return int(int64(read) * 100 / int64(total))
}
