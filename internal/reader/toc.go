package reader

import (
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
func (r *Model) layoutTOC() {
	r.tocEntries = nil
	previous := -1
	for i, page := range r.pages {
		if page.section != previous {
			r.tocEntries = append(r.tocEntries, tocEntry{page.section, i, r.sectionLabel(page.section)})
			previous = page.section
		}
	}
}

func (r Model) tocViewport() modalViewport {
	return r.scrollableModal(len(r.tocEntries))
}

func (r *Model) openTOC() {
	r.helpOffset = -1
	r.sessionOffset = -1
	r.tocOffset, r.tocSelected = 0, 0
	section, ok := r.currentSection()
	for i, entry := range r.tocEntries {
		if ok && entry.section == section {
			r.tocSelected = i
			break
		}
	}
	r.keepTOCSelectionVisible()
}

func (r *Model) keepTOCSelectionVisible() {
	v := r.tocViewport()
	r.tocOffset = min(v.lastOffset(), r.tocSelected, max(r.tocOffset, r.tocSelected-v.visible+1))
}

func (r *Model) scrollTOC(delta int) {
	v := r.tocViewport()
	r.tocOffset = scrollModalOffset(r.tocOffset, delta, v.lastOffset())
	r.tocSelected = min(max(r.tocOffset, r.tocSelected), max(0, len(r.tocEntries)-1), r.tocOffset+v.visible-1)
}

func (r *Model) tocKey(msg tea.KeyPressMsg) tea.Cmd {
	v := r.tocViewport()
	cmd := v.handleKey(msg, &r.tocSelected, max(0, len(r.tocEntries)-1), func() tea.Cmd {
		return r.jumpToTOCEntry(r.tocSelected)
	})
	if r.tocSelected < 0 {
		r.tocOffset = -1
	} else if r.tocOffset >= 0 {
		r.keepTOCSelectionVisible()
	}
	return cmd
}

// jumpToTOCEntry closes the panel and jumps to the chapter at index,
// or does nothing when the index is out of range.
func (r *Model) jumpToTOCEntry(index int) tea.Cmd {
	entries := r.tocEntries
	if index < 0 || index >= len(entries) {
		return nil
	}
	r.tocOffset = -1
	r.historyTop = -1
	return r.jumpToPage(entries[index].page, false)
}

// tocClick handles a click inside or outside the table of contents.
// Clicking a chapter jumps to its first page; the close button or a
// click outside closes the panel; other clicks inside leave it open.
// x, y are frame coordinates (terminal column minus the side margin).
func (r *Model) tocClick(x, y int) tea.Cmd {
	viewport := r.tocViewport()
	box := viewport.box
	if box.dismissesOnClick(x, y) {
		r.tocOffset = -1
		return nil
	}
	row := y - box.y - modalBodyRow
	if row < 0 || row >= viewport.visible || x == box.x || x == box.x+box.width-1 {
		return nil
	}
	return r.jumpToTOCEntry(r.tocOffset + row)
}

// overlayTOC renders visible chapters and highlights the current chapter.
func (r Model) overlayTOC(rows []string) []string {
	palette := r.palette()
	viewport := r.tocViewport()
	start, end := viewport.window(r.tocOffset)
	inner := modalInnerWidth(viewport.box.width)
	body := make([]string, 0, end-start)
	for i, entry := range r.tocEntries[start:end] {
		label := ansi.Truncate(entry.label, inner-2, "…")
		if start+i == r.tocSelected {
			body = append(body, palette.accent.Render("❯ "+label))
		} else {
			body = append(body, "  "+label)
		}
	}
	return viewport.overlay(rows, "Table of contents", body, palette)
}
