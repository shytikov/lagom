package reader

import (
	"sort"
	"time"
)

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
	if next < len(r.pages) && r.pages[next].section == section &&
		(next == 0 || r.pages[next-1].section != section) {
		return next
	}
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

// resetSeen starts the seen span at the first line of the current page.
func (r *Model) resetSeen() {
	start := r.pages[r.current].start()
	r.seen = textLine{start: start, end: start}
}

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
	return percentOf(r.visibleSpan().end, len(r.book.Sections[section].Text))
}

// readingPercent is the percentage of book text revealed so far, using
// the book-wide byte offset so it is stable across resizes.
func (r Model) readingPercent() int {
	section, ok := r.currentSection()
	if !ok {
		return 0
	}
	return percentOf(r.sectionStarts[section]+r.visibleSpan().end, r.sectionStarts[len(r.book.Sections)])
}
