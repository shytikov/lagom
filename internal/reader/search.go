package reader

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/shytikov/lagom/internal/publication"
)

const maxSearchBytes = 1024

type searchMatch struct {
	section int
	start   int
	end     int
}

// overlaps reports whether this match intersects a half-open range in a section.
func (match searchMatch) overlaps(section, start, end int) bool {
	return match.section == section && max(start, match.start) < min(end, match.end)
}

type bookSearch struct {
	open    bool
	draft   string
	noMatch bool
	cancel  context.CancelFunc
	id      uint64
	pattern *regexp.Regexp
	match   searchMatch
}

// stop cancels the active scan and invalidates any result already in flight.
func (search *bookSearch) stop() {
	if search.cancel != nil {
		search.cancel()
		search.id++
		search.cancel = nil
	}
}

type searchResultMsg struct {
	id      uint64
	pattern *regexp.Regexp
	match   searchMatch
	found   bool
}

// openSearch resets the query and closes other panels before showing search.
func (m *Model) openSearch() {
	m.search.stop()
	m.search.open = true
	m.search.draft = ""
	m.search.noMatch = false
	m.helpOffset, m.tocOffset, m.sessionOffset = -1, -1, -1
}

func (m *Model) closeSearch() {
	m.search.stop()
	m.search.open = false
}

func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.closeSearch()
	case "enter":
		if m.search.cancel != nil {
			return nil
		}
		words := strings.Fields(m.search.draft)
		if len(words) == 0 || len(m.pages) == 0 {
			return nil
		}
		for i, word := range words {
			words[i] = regexp.QuoteMeta(word)
		}
		// Treat the query as literal words with flexible whitespace between them.
		pattern := regexp.MustCompile(`(?i)` + strings.Join(words, `[\s\p{Z}]+`))
		return m.findMatch(pattern, false, false)
	case "backspace", "ctrl+h":
		start := 0
		for graphemes := uniseg.NewGraphemes(m.search.draft); graphemes.Next(); {
			start, _ = graphemes.Positions()
		}
		m.editSearch(m.search.draft[:start])
	case "space":
		m.appendSearch(" ")
	default:
		if msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.appendSearch(msg.Text)
		}
	}
	return nil
}

func (m *Model) editSearch(text string) {
	m.search.stop()
	m.search.draft = text
	m.search.noMatch = false
}

// appendSearch normalizes whitespace, drops control characters, and caps
// the query at maxSearchBytes without splitting a UTF-8 rune.
func (m *Model) appendSearch(text string) {
	if text == "" {
		return
	}
	var added strings.Builder
	available := maxSearchBytes - len(m.search.draft)
	for _, char := range text {
		if unicode.IsSpace(char) {
			char = ' '
		}
		if unicode.IsControl(char) {
			continue
		}
		size := utf8.RuneLen(char)
		if size > available {
			break
		}
		added.WriteRune(char)
		available -= size
	}
	if added.Len() > 0 {
		m.editSearch(m.search.draft + added.String())
	}
}

// findMatch captures offsets in the book so the result remains valid after reflow.
func (m *Model) findMatch(pattern *regexp.Regexp, backward, repeat bool) tea.Cmd {
	if pattern == nil || m.search.cancel != nil || !m.fits() || len(m.pages) == 0 {
		return nil
	}
	page := m.pages[m.current]
	offset := page.start()
	if backward {
		offset = page.end()
	}
	match := m.search.match
	if repeat && match.section == page.section && match.start >= page.start() && match.start < page.end() {
		// Advance from the current match edge so n/N never returns the same match.
		offset = match.end
		if backward {
			offset = match.start
		}
	}

	m.search.id++
	ctx, cancel := context.WithCancel(context.Background())
	m.search.cancel, m.search.noMatch = cancel, false
	id, sections, section := m.search.id, m.book.Sections, page.section
	return func() tea.Msg {
		match, found := scanBook(ctx, sections, pattern, section, offset, backward)
		return searchResultMsg{id: id, pattern: pattern, match: match, found: found}
	}
}

// scanBook starts at the given offset and wraps at the ends of the book.
func scanBook(ctx context.Context, sections []publication.Section, pattern *regexp.Regexp, section, offset int, backward bool) (searchMatch, bool) {
	if len(sections) == 0 {
		return searchMatch{}, false
	}
	index := section
	for step := 0; step <= len(sections); step++ {
		if ctx.Err() != nil {
			return searchMatch{}, false
		}
		text := sections[index].Text
		// A search from the section boundary already covered the entire
		// starting section on its first visit.
		if step == len(sections) && ((!backward && offset == 0) || (backward && offset == len(text))) {
			break
		}
		var match []int
		if backward {
			if step == 0 {
				text = text[:offset]
			}
			match = lastMatch(ctx, pattern, text)
		} else {
			start := 0
			if step == 0 {
				start = offset
			}
			match = pattern.FindStringIndex(text[start:])
			if match != nil {
				match[0] += start
				match[1] += start
			}
		}
		if match != nil {
			return searchMatch{section: index, start: match[0], end: match[1]}, true
		}
		if backward {
			index = (index + len(sections) - 1) % len(sections)
		} else {
			index = (index + 1) % len(sections)
		}
	}
	return searchMatch{}, false
}

// lastMatch keeps memory bounded for queries that appear throughout a chapter.
func lastMatch(ctx context.Context, pattern *regexp.Regexp, text string) []int {
	const batchSize = 128
	var last []int
	for start := 0; start < len(text); {
		if ctx.Err() != nil {
			return nil
		}
		matches := pattern.FindAllStringIndex(text[start:], batchSize)
		if len(matches) == 0 {
			break
		}
		last = matches[len(matches)-1]
		last[0] += start
		last[1] += start
		if len(matches) < batchSize {
			break
		}
		start = last[1]
	}
	return last
}

// applySearchResult ignores stale scans, then moves the reader to a match
// and anchors the matching text in the page.
func (m *Model) applySearchResult(result searchResultMsg) {
	if m.search.cancel == nil || result.id != m.search.id {
		return
	}
	m.search.cancel()
	m.search.cancel = nil
	if !result.found {
		m.search.noMatch = true
		return
	}
	match := result.match
	m.search.pattern, m.search.match = result.pattern, match
	m.search.open = false
	m.historyTop = -1
	target := m.pageContaining(match.section, match.start)
	if target != m.current {
		m.finishStream()
		m.turnPage(target, time.Now(), true)
		m.startStream(true)
	} else if m.streaming || m.revealed < m.pages[m.current].end() {
		m.finishStream()
		m.anchorStreamView()
	}
	m.pageAnchor = match.start
	m.PersistSession()
}

func (m Model) searchBoxRect() rect {
	const searchFieldWidth = 32
	inner := max(searchFieldWidth, ansi.StringWidth("Search book"), ansi.StringWidth("[Enter] Find · Esc"))
	width := min(m.modalBoxWidth(), inner+4)
	height := min(modalBodyRow+4, m.transcriptHeight()+composerGap)
	return m.modalRect(width, height)
}

func (m Model) overlaySearch(rows []string) []string {
	box := m.searchBoxRect()
	inner := modalInnerWidth(box.width)
	query := m.search.draft
	// Keep the end of the field visible while typing.
	for cut := max(0, ansi.StringWidth(query)-(inner-3)); cut > 0; cut++ {
		tail := ansi.TruncateLeft(query, cut, "")
		if ansi.StringWidth(tail) <= inner-3 {
			query = tail
			break
		}
	}
	status := m.palette().accent.Render("[Enter] Find") + " · Esc"
	switch {
	case m.search.cancel != nil:
		status = "Searching…"
	case m.search.noMatch:
		status = "No matches"
	}
	body := []string{
		m.palette().boxHeader("Search book", inner),
		m.renderPrompt() + query + m.renderCursor(),
		"",
		status,
	}
	return box.overlay(rows, renderModalBox(body))
}
