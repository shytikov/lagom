package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
)

// tocEntry is one chapter in the table of contents: a section that has
// at least one page, with the label the footer would show for it.
type tocEntry struct {
	section int
	page    int
	label   string
	depth   int
}

// layoutTOC indexes the first page of each chapter after pagination.
func (m *Model) layoutTOC() {
	m.overlays.toc.entries = nil
	if len(m.book.TOC) > 0 {
		firstPage := make(map[int]int)
		for i, page := range m.pages {
			if _, exists := firstPage[page.section]; !exists {
				firstPage[page.section] = i
			}
		}
		hasNavigableEntry := false
		var appendEntries func([]publication.NavigationEntry, int)
		appendEntries = func(entries []publication.NavigationEntry, depth int) {
			for _, entry := range entries {
				page, ok := firstPage[entry.Section]
				if !ok {
					page = -1
				} else {
					hasNavigableEntry = true
				}
				m.overlays.toc.entries = append(m.overlays.toc.entries, tocEntry{section: entry.Section, page: page, label: entry.Title, depth: depth})
				appendEntries(entry.Children, depth+1)
			}
		}
		appendEntries(m.book.TOC, 0)
		if hasNavigableEntry {
			return
		}
		m.overlays.toc.entries = nil
	}
	previous := -1
	for i, page := range m.pages {
		if page.section != previous {
			m.overlays.toc.entries = append(m.overlays.toc.entries, tocEntry{section: page.section, page: i, label: m.sectionLabel(page.section)})
			previous = page.section
		}
	}
}

func (m Model) tocViewport() overlayViewport {
	return m.scrollableOverlay(len(m.overlays.toc.entries))
}

// openTOC closes other panels, then selects the current chapter in the
// table of contents.
func (m *Model) openTOC() {
	m.closePanels()
	m.overlays.toc.offset, m.overlays.toc.selected = 0, 0
	section, ok := m.currentSection()
	for i, entry := range m.overlays.toc.entries {
		if ok && entry.section == section {
			m.overlays.toc.selected = i
			break
		}
	}
	m.keepTOCSelectionVisible()
}

func (m *Model) keepTOCSelectionVisible() {
	v := m.tocViewport()
	m.overlays.toc.offset = v.offsetForSelection(m.overlays.toc.offset, m.overlays.toc.selected)
}

func (m *Model) scrollTOC(delta int) {
	v := m.tocViewport()
	m.overlays.toc.offset = scrollOverlayOffset(m.overlays.toc.offset, delta, v.lastOffset())
	m.overlays.toc.selected = min(max(m.overlays.toc.offset, m.overlays.toc.selected), max(0, len(m.overlays.toc.entries)-1), m.overlays.toc.offset+v.visible-1)
}

func (m *Model) tocKey(msg tea.KeyPressMsg) tea.Cmd {
	v := m.tocViewport()
	cmd := v.handleKey(msg, &m.overlays.toc.selected, max(0, len(m.overlays.toc.entries)-1), func() tea.Cmd {
		return m.jumpToTOCEntry(m.overlays.toc.selected)
	})
	if m.overlays.toc.selected < 0 {
		m.overlays.toc.offset = -1
	} else if m.overlays.toc.offset >= 0 {
		m.keepTOCSelectionVisible()
	}
	return cmd
}

// jumpToTOCEntry closes the panel and jumps to the chapter at index,
// or does nothing when the index is out of range.
func (m *Model) jumpToTOCEntry(index int) tea.Cmd {
	entries := m.overlays.toc.entries
	if index < 0 || index >= len(entries) {
		return nil
	}
	if entries[index].page < 0 {
		return nil
	}
	m.overlays.toc.offset = -1
	m.historyTop = -1
	return m.jumpToPage(entries[index].page, false)
}

// skipChapter moves to the nearest navigable chapter start in the given
// direction, using TOC entries or section starts when no authored TOC exists.
func (m *Model) skipChapter(delta int) tea.Cmd {
	target := -1
	for _, entry := range m.overlays.toc.entries {
		if entry.page < 0 {
			continue
		}
		if delta < 0 && entry.page < m.current && entry.page > target {
			target = entry.page
		}
		if delta > 0 && entry.page > m.current && (target < 0 || entry.page < target) {
			target = entry.page
		}
	}
	if target < 0 {
		return nil
	}
	m.historyTop = -1
	return m.jumpToPage(target, false)
}

// tocClick handles a click inside or outside the table of contents.
// Clicking a chapter jumps to its first page; the close button or a
// click outside closes the panel; other clicks inside leave it open.
// x, y are frame coordinates (terminal column minus the side margin).
func (m *Model) tocClick(x, y int) tea.Cmd {
	viewport := m.tocViewport()
	box := viewport.box
	if box.dismissesOnClick(x, y) {
		m.overlays.toc.offset = -1
		return nil
	}
	row := y - box.y - overlayBodyRow
	if row < 0 || row >= viewport.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	return m.jumpToTOCEntry(m.overlays.toc.offset + row)
}

func (m Model) overlayTOC(rows []string) []string {
	viewport := m.tocViewport()
	start, end := viewport.window(m.overlays.toc.offset)
	inner := overlayInnerWidth(viewport.box.width)
	body := make([]string, 0, end-start)
	for i, entry := range m.overlays.toc.entries[start:end] {
		indent := min(inner-2, entry.depth*2)
		prefix := strings.Repeat(" ", indent)
		if start+i == m.overlays.toc.selected {
			prefix += m.renderCursor() + " "
		} else {
			prefix += strings.Repeat(" ", indentLength)
		}
		label := ansi.Truncate(entry.label, inner-ansi.StringWidth(prefix), "…")
		if entry.page < 0 {
			label = readerDimStyle.Render(label)
		}
		body = append(body, prefix+label)
	}
	if len(body) == 0 {
		body = append(body, readerDimStyle.Render("No chapters"))
	}
	return viewport.overlay(rows, body, m.palette())
}
