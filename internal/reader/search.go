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

	"github.com/shytikov/lagom/internal/epub"
)

const maxSearchBytes = 1024

type searchMatch struct {
	section int
	start   int
	end     int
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

type searchResultMsg struct {
	id      uint64
	pattern *regexp.Regexp
	match   searchMatch
	found   bool
}

func (r *Model) openSearch() {
	r.cancelSearch()
	r.search.open = true
	r.search.draft = ""
	r.search.noMatch = false
	r.helpOffset, r.tocOffset, r.sessionOffset = -1, -1, -1
}

func (r *Model) closeSearch() {
	r.cancelSearch()
	r.search.open = false
}

func (r *Model) cancelSearch() {
	if r.search.cancel != nil {
		r.search.cancel()
		r.search.id++
		r.search.cancel = nil
	}
}

func (r *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		r.closeSearch()
	case "enter":
		if r.search.cancel != nil {
			return nil
		}
		words := strings.Fields(r.search.draft)
		if len(words) == 0 || len(r.pages) == 0 {
			return nil
		}
		for i, word := range words {
			words[i] = regexp.QuoteMeta(word)
		}
		pattern := regexp.MustCompile(`(?i)` + strings.Join(words, `[\s\p{Z}]+`))
		return r.findMatch(pattern, false, false)
	case "backspace", "ctrl+h":
		start := 0
		for graphemes := uniseg.NewGraphemes(r.search.draft); graphemes.Next(); {
			start, _ = graphemes.Positions()
		}
		r.editSearch(r.search.draft[:start])
	case "space":
		r.appendSearch(" ")
	default:
		if msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			r.appendSearch(msg.Text)
		}
	}
	return nil
}

func (r *Model) editSearch(text string) {
	r.cancelSearch()
	r.search.draft = text
	r.search.noMatch = false
}

func (r *Model) appendSearch(text string) {
	if text == "" {
		return
	}
	var added strings.Builder
	available := maxSearchBytes - len(r.search.draft)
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
		r.editSearch(r.search.draft + added.String())
	}
}

// findMatch captures offsets in the book so the result remains valid after reflow.
func (r *Model) findMatch(pattern *regexp.Regexp, backward, repeat bool) tea.Cmd {
	if pattern == nil || r.search.cancel != nil || !r.fits() || len(r.pages) == 0 {
		return nil
	}
	page := r.pages[r.current]
	offset := page.start()
	if backward {
		offset = page.end()
	}
	match := r.search.match
	if repeat && match.section == page.section && match.start >= page.start() && match.start < page.end() {
		offset = match.end
		if backward {
			offset = match.start
		}
	}

	r.search.id++
	ctx, cancel := context.WithCancel(context.Background())
	r.search.cancel, r.search.noMatch = cancel, false
	id, sections, section := r.search.id, r.book.Sections, page.section
	return func() tea.Msg {
		match, found := scanBook(ctx, sections, pattern, section, offset, backward)
		return searchResultMsg{id: id, pattern: pattern, match: match, found: found}
	}
}

// scanBook starts at the given offset and wraps at the ends of the book.
func scanBook(ctx context.Context, sections []epub.Section, pattern *regexp.Regexp, section, offset int, backward bool) (searchMatch, bool) {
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

func (r *Model) applySearchResult(result searchResultMsg) {
	if r.search.cancel == nil || result.id != r.search.id {
		return
	}
	r.search.cancel()
	r.search.cancel = nil
	if !result.found {
		r.search.noMatch = true
		return
	}
	match := result.match
	r.search.pattern, r.search.match = result.pattern, match
	r.search.open = false
	r.historyTop = -1
	target := r.pageContaining(match.section, match.start)
	if target != r.current {
		r.finishStream()
		r.turnPage(target, time.Now(), true)
		r.startStream(true)
	} else if r.streaming || r.revealed < r.pages[r.current].end() {
		r.finishStream()
		r.anchorStreamView()
	}
	r.pageAnchor = match.start
	r.PersistSession()
}

func (r Model) searchBoxRect() rect {
	const searchFieldWidth = 32
	inner := max(searchFieldWidth, ansi.StringWidth("Search book"), ansi.StringWidth("[Enter] Find · Esc"))
	width := min(r.modalBoxWidth(), inner+4)
	height := min(modalBodyRow+4, r.transcriptHeight()+composerGap)
	return r.modalRect(width, height)
}

func (r Model) overlaySearch(rows []string) []string {
	box := r.searchBoxRect()
	inner := modalInnerWidth(box.width)
	query := r.search.draft
	// Keep the end of the field visible while typing.
	for cut := max(0, ansi.StringWidth(query)-(inner-3)); cut > 0; cut++ {
		tail := ansi.TruncateLeft(query, cut, "")
		if ansi.StringWidth(tail) <= inner-3 {
			query = tail
			break
		}
	}
	palette := r.palette()
	status := palette.accent.Render("[Enter] Find") + " · Esc"
	switch {
	case r.search.cancel != nil:
		status = "Searching…"
	case r.search.noMatch:
		status = "No matches"
	}
	body := []string{
		boxHeader("Search book", inner, palette),
		palette.accent.Render("❯ ") + query + renderCursor(palette),
		"",
		status,
	}
	return overlayBox(rows, renderModalBox(body, palette), box)
}
