// Package reader implements the terminal reading session as a Bubble Tea model.
package reader

import (
	"math/rand/v2"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

// Model is the Bubble Tea model for one reading session. It repaginates
// the book on resize and rewraps archived text to the new width.
type Model struct {
	book publication.Contents

	width, height int
	pages         []page
	wrapped       map[int][][]wrappedParagraph
	wrappedOrder  []int // Insertion order of wrapped, for oldest-first eviction.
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
	dialogWindow    *dialogWindowState
	tocSelected     int
	tocOffset       int // -1 hides the table of contents.
	tocEntries      []tocEntry
	sessionEntries  []sessionEntry
	sessionOffset   int // -1 hides the picker.
	sessionSelected int
	sessionError    string
	sessionOpening  bool   // Prevent repeated Enter from launching duplicate book loads.
	sessionOpenID   uint64 // Rejects results from canceled or superseded loads.
	speedOverlay    bool
	speedOverlayID  uint64
	paperMode       bool
	helpRowsWidth   int
	helpRowsCache   []string
	confirmQuit     bool // Quit confirmation dialog is open.
	quitSelected    bool // Quit has focus instead of Stay.
	search          bookSearch
	loading         bool
	startupErr      error
	startupLoader   StartupLoader

	session           sessions.State
	sessionModifiedAt time.Time
	restoredAt        time.Time

	resizeID uint64 // Only the latest debounced resize may reflow the pages.
}

type resizeDebounceMsg struct {
	id   uint64
	size tea.WindowSizeMsg
}

type sessionOpenedMsg struct {
	id      uint64
	book    publication.Contents
	session sessions.State
	err     error
}

type startupOpenedMsg struct {
	book    publication.Contents
	session sessions.State
	speed   int
	err     error
}

// StartupLoader prepares the book and its session after the terminal UI starts.
type StartupLoader func() (publication.Contents, sessions.State, int, error)

// tick schedules msg after delay.
func tick[T tea.Msg](delay time.Duration, msg T) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return msg })
}

// maxCachedWidths bounds the per-width wrapped-paragraph cache; the
// oldest entry is evicted when a new width arrives at capacity.
const maxCachedWidths = 3

// New starts with the session's saved position or the first page when
// the terminal reports its size. A speed outside MinSpeed through
// MaxSpeed selects instant mode.
func New(book publication.Contents, session sessions.State, speed int) Model {
	if speed < MinSpeed || speed > MaxSpeed {
		speed = InstantSpeed
	}
	sectionStarts := make([]int, len(book.Sections)+1)
	sectionWords := make([]int, len(book.Sections)+1)
	wordEnds := make([][]int, len(book.Sections))
	// Precompute word boundaries once: pagination and ETAs binary-search them
	// repeatedly as the view resizes and turns finish.
	for i, section := range book.Sections {
		sectionStarts[i+1] = sectionStarts[i] + len(section.Text)
		wordEnds[i] = slices.Collect(wordEndOffsets(section.Text))
		sectionWords[i+1] = sectionWords[i] + len(wordEnds[i])
	}
	return Model{
		book:              book,
		wrapped:           make(map[int][][]wrappedParagraph),
		rng:               rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		speed:             speed,
		historyTop:        -1,
		liveCache:         &liveTurnCache{},
		infoOffset:        -1,
		helpOffset:        -1,
		dialogWindow:      &dialogWindowState{},
		tocOffset:         -1,
		sessionOffset:     -1,
		paperMode:         session.PaperMode,
		session:           session,
		sessionModifiedAt: sessions.FileModTime(session.CachePath),
		sectionStarts:     sectionStarts,
		sectionWords:      sectionWords,
		wordEnds:          wordEnds,
	}
}

// NewLoading starts with a loading screen and prepares the book asynchronously.
func NewLoading(load StartupLoader, session sessions.State) Model {
	return Model{
		loading:       true,
		startupLoader: load,
		session:       session,
		paperMode:     session.PaperMode,
		streaming:     true,
	}
}

// StartupError reports an error raised while preparing the initial book.
func (m Model) StartupError() error { return m.startupErr }

// Init starts the initial book load after Bubble Tea has entered the terminal UI.
func (m Model) Init() tea.Cmd {
	if !m.loading || m.startupLoader == nil {
		return nil
	}
	load := m.startupLoader
	loadCmd := func() tea.Msg {
		book, session, speed, err := load()
		return startupOpenedMsg{book: book, session: session, speed: speed, err: err}
	}
	return tea.Batch(loadCmd, m.labelTick(labelSpinDelay))
}

// Update dispatches messages. Resize events after the first pagination
// are debounced: each WindowSizeMsg bumps resizeID and schedules a tick,
// and only the tick matching the latest ID applies the pending size, so
// rapid drags do not reflow repeatedly. The first size applies at once
// because pagination does not exist yet.
func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case startupOpenedMsg:
		m.loading = false
		m.startupLoader = nil
		if msg.err != nil {
			m.startupErr = msg.err
			return m, tea.Quit
		}
		next := New(msg.book, msg.session, msg.speed)
		return next, next.applyResize(m.width, m.height)
	case sessionOpenedMsg:
		// Opening the picker can be canceled or superseded while books.Open runs.
		if !m.sessionOpening || msg.id != m.sessionOpenID {
			return m, nil
		}
		if msg.err != nil {
			m.sessionOpening = false
			m.sessionError = msg.err.Error()
			return m, nil
		}
		if msg.session.BookPath != "" {
			if currentPath, err := sessions.Path(msg.session.BookPath); err != nil || currentPath != msg.session.CachePath {
				m.sessionOpening = false
				m.sessionError = "book has changed since this session was saved"
				return m, nil
			}
		}
		// Pass the saved speed through unchanged: New normalizes an
		// out-of-range value to instant mode, preserving a saved
		// instant (0) speed instead of falling back to the current one.
		next := New(msg.book, msg.session, msg.session.Speed)
		// Keep pending ticks from this model from matching the first stream
		// started by the replacement model.
		next.streamID = m.streamID
		cmd := next.applyResize(m.width, m.height)
		return next, cmd
	case tea.WindowSizeMsg:
		if m.loading {
			m.width, m.height = msg.Width, msg.Height
			return m, nil
		}
		var overlayCmd tea.Cmd
		if m.dialogWindowOpen() {
			overlayCmd = m.dialogWindow.stack.Update(msg)
		}
		if len(m.pages) > 0 {
			m.resizeID++
			return m, tea.Batch(overlayCmd, tick(80*time.Millisecond, resizeDebounceMsg{id: m.resizeID, size: msg}))
		}
		cmd := m.applyResize(msg.Width, msg.Height)
		if m.paperMode {
			m.PersistSession()
		}
		return m, tea.Batch(overlayCmd, cmd)
	case resizeDebounceMsg:
		if msg.id == m.resizeID {
			cmd := m.applyResize(msg.size.Width, msg.size.Height)
			return m, cmd
		}
	case streamTickMsg:
		if int(msg) == m.streamID && m.streaming {
			cmd := m.advanceStream()
			return m, cmd
		}
	case labelTickMsg:
		if int(msg) == m.streamID && m.streaming {
			m.labelFrame++
			return m, m.labelTick(labelSpinDelay)
		}
	case speedOverlayMsg:
		if uint64(msg) == m.speedOverlayID && m.speedOverlay {
			m.speedOverlay = false
		}
	case searchResultMsg:
		m.applySearchResult(msg)
	case tea.PasteMsg:
		if m.search.open {
			m.appendSearch(msg.Content)
		}
	case tea.MouseClickMsg:
		if m.dialogWindowOpen() {
			cmd := m.updateDialogMouse(msg)
			return m, cmd
		}
		return m, m.mouseClick(msg)
	case tea.MouseWheelMsg:
		if m.dialogWindowOpen() {
			cmd := m.dialogWindow.stack.Update(msg)
			m.mouseWheel(msg)
			return m, cmd
		}
		m.mouseWheel(msg)
	case tea.MouseMotionMsg:
		if m.dialogWindowOpen() {
			return m, m.updateDialogMouse(msg)
		}
	case tea.MouseReleaseMsg:
		if m.dialogWindowOpen() {
			return m, m.updateDialogMouse(msg)
		}
	case tea.KeyPressMsg:
		if m.loading {
			if isInterruptKey(msg) {
				return m, tea.Quit
			}
			return m, nil
		}
		if m.dialogWindowOpen() {
			if isInterruptKey(msg) {
				return m, tea.Quit
			}
			stackCmd := m.dialogWindow.stack.Update(msg)
			if !m.dialogWindowOpen() {
				m.closeActiveDialog()
				m.dialogWindow.kind = ""
				m.dialogWindow.dragging = false
				return m, stackCmd
			}
			cmd := m.handleKey(msg)
			m.syncDialogWindow()
			return m, tea.Batch(stackCmd, cmd)
		}
		cmd := m.handleKey(msg)
		return m, cmd
	}
	return m, nil
}

// mouseClick routes clicks to the topmost open panel before checking the
// clickable book, chapter, and session labels in the main view.
func (m *Model) mouseClick(msg tea.MouseClickMsg) tea.Cmd {
	if !m.fits() || msg.Button != tea.MouseLeft {
		return nil
	}
	x := msg.X - paneMargin
	if m.confirmQuit {
		if m.quitClick(x, msg.Y) {
			return tea.Quit
		}
		return nil
	}
	if m.search.open {
		if m.searchBoxRect().dismissesOnClick(x, msg.Y) {
			m.closeSearch()
		}
		return nil
	}
	if m.sessionOffset >= 0 {
		return m.sessionClick(x, msg.Y)
	}
	if m.tocOffset >= 0 {
		return m.tocClick(x, msg.Y)
	}
	if m.helpOffset >= 0 {
		m.helpClick(x, msg.Y)
		return nil
	}
	if m.infoOffset >= 0 {
		_, viewport := m.bookInfoLayout()
		if viewport.box.dismissesOnClick(x, msg.Y) {
			m.infoOffset = -1
		}
		return nil
	}
	if m.clickedBookTitle(msg.X, msg.Y) {
		m.openBookInfo()
	}
	if m.clickedFooterChapter(msg.X, msg.Y) {
		m.openTOC()
	}
	if m.clickedSessionLabel(msg.X, msg.Y) {
		m.openSessions()
	}
	return nil
}

// mouseWheel scrolls the topmost open panel, or the transcript when no
// panel is open.
func (m *Model) mouseWheel(msg tea.MouseWheelMsg) {
	if m.confirmQuit || m.search.open || !m.fits() {
		return
	}
	delta := 3
	switch msg.Button {
	case tea.MouseWheelUp:
		delta = -3
	case tea.MouseWheelDown:
	default:
		return
	}
	switch {
	case m.sessionOffset >= 0:
		m.scrollSessions(delta)
	case m.infoOffset >= 0:
		m.scrollBookInfo(delta)
	case m.tocOffset >= 0:
		m.scrollTOC(delta)
	case m.helpOffset >= 0:
		m.scrollHelp(delta)
	default:
		m.scrollHistory(delta)
	}
}

// applyResize resizes and restores the scroll positions of open panels.
// It rewraps history when the width changes or the terminal becomes
// large enough to render the reader again.
func (m *Model) applyResize(width, height int) tea.Cmd {
	oldWidth := m.width
	wasFit := m.fits()
	cmd := m.resize(width, height)
	if !m.fits() {
		// The compact view only exposes quit controls; stale panels would
		// otherwise reappear when the terminal grows again.
		m.closeSearch()
		m.infoOffset = -1
		m.helpOffset = -1
		m.sessionOffset = -1
		m.tocOffset = -1
	}
	if m.fits() && (!wasFit || oldWidth != m.width) {
		// Keep a turn selected by the arrow keys aligned after rewrapping.
		pinned := -1
		if m.historyTop >= 0 {
			for i, turn := range m.history {
				if turn.firstRow == m.historyTop {
					pinned = i
					break
				}
			}
		}
		m.layoutHistory()
		if pinned >= 0 {
			m.historyTop = m.history[pinned].firstRow
		}
		if m.streamTopValid {
			m.anchorStreamView()
		}
	}
	if m.fits() && m.historyTop >= 0 {
		m.historyTop, _ = m.historyWindow(len(m.historyLines) + len(m.liveTurnRows()))
	}
	if m.infoOffset >= 0 {
		m.scrollBookInfo(0)
	}
	if m.helpOffset >= 0 {
		m.scrollHelp(0)
	}
	if m.tocOffset >= 0 {
		m.keepTOCSelectionVisible()
	}
	return cmd
}
