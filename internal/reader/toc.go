package reader

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// tocEntry is one chapter in the table of contents: a section that has
// at least one page, with the label the footer would show for it.
type tocEntry struct {
	section int
	page    int
	label   string
}

// layoutTOC indexes the first page of each chapter after pagination.
func (m *Model) layoutTOC() {
	m.tocEntries = nil
	previous := -1
	for i, page := range m.pages {
		if page.section != previous {
			m.tocEntries = append(m.tocEntries, tocEntry{page.section, i, m.sectionLabel(page.section)})
			previous = page.section
		}
	}
}

func (m Model) tocViewport() modalViewport {
	return m.scrollableModal(len(m.tocEntries))
}

// openTOC closes the help and session panels, then selects the current
// chapter in the table of contents.
func (m *Model) openTOC() {
	m.helpOffset = -1
	m.sessionOffset = -1
	m.tocOffset, m.tocSelected = 0, 0
	section, ok := m.currentSection()
	for i, entry := range m.tocEntries {
		if ok && entry.section == section {
			m.tocSelected = i
			break
		}
	}
	m.keepTOCSelectionVisible()
}

func (m *Model) keepTOCSelectionVisible() {
	v := m.tocViewport()
	m.tocOffset = min(v.lastOffset(), m.tocSelected, max(m.tocOffset, m.tocSelected-v.visible+1))
}

func (m *Model) scrollTOC(delta int) {
	v := m.tocViewport()
	m.tocOffset = scrollModalOffset(m.tocOffset, delta, v.lastOffset())
	m.tocSelected = min(max(m.tocOffset, m.tocSelected), max(0, len(m.tocEntries)-1), m.tocOffset+v.visible-1)
}

func (m *Model) tocKey(msg tea.KeyPressMsg) tea.Cmd {
	v := m.tocViewport()
	cmd := v.handleKey(msg, &m.tocSelected, max(0, len(m.tocEntries)-1), func() tea.Cmd {
		return m.jumpToTOCEntry(m.tocSelected)
	})
	if m.tocSelected < 0 {
		m.tocOffset = -1
	} else if m.tocOffset >= 0 {
		m.keepTOCSelectionVisible()
	}
	return cmd
}

// jumpToTOCEntry closes the panel and jumps to the chapter at index,
// or does nothing when the index is out of range.
func (m *Model) jumpToTOCEntry(index int) tea.Cmd {
	entries := m.tocEntries
	if index < 0 || index >= len(entries) {
		return nil
	}
	m.tocOffset = -1
	m.historyTop = -1
	return m.jumpToPage(entries[index].page, false)
}

// tocClick handles a click inside or outside the table of contents.
// Clicking a chapter jumps to its first page; the close button or a
// click outside closes the panel; other clicks inside leave it open.
// x, y are frame coordinates (terminal column minus the side margin).
func (m *Model) tocClick(x, y int) tea.Cmd {
	viewport := m.tocViewport()
	box := viewport.box
	if box.dismissesOnClick(x, y) {
		m.tocOffset = -1
		return nil
	}
	row := y - box.y - modalBodyRow
	if row < 0 || row >= viewport.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	return m.jumpToTOCEntry(m.tocOffset + row)
}

// overlayTOC renders visible chapters and highlights the current chapter.
func (m Model) overlayTOC(rows []string) []string {
	viewport := m.tocViewport()
	start, end := viewport.window(m.tocOffset)
	inner := modalInnerWidth(viewport.box.width)
	body := make([]string, 0, end-start)
	for i, entry := range m.tocEntries[start:end] {
		label := ansi.Truncate(entry.label, inner-2, "…")
		if start+i == m.tocSelected {
			body = append(body, m.renderPrompt()+label)
		} else {
			body = append(body, strings.Repeat(" ", indentLength)+label)
		}
	}
	return viewport.overlay(rows, "Table of contents", body, m.palette())
}
