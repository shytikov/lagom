package reader

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// tocEntry is one chapter in the table of contents: a section that has
// at least one page, with the label the footer would show for it.
type tocEntry struct {
	section int
	label   string
}

// tocEntries lists the sections with pages, in reading order. Sections
// with no pages are skipped because there is nowhere to jump to.
// Pages are generated section by section, so consecutive duplicates
// are the only ones to drop.
func (r Model) tocEntries() []tocEntry {
	var entries []tocEntry
	for _, p := range r.pages {
		if len(entries) > 0 && entries[len(entries)-1].section == p.section {
			continue
		}
		entries = append(entries, tocEntry{section: p.section, label: r.sectionLabel(p.section)})
	}
	return entries
}

// tocBoxHeight fits every chapter when the transcript is tall enough,
// otherwise fills the transcript area and scrolls.
func (r Model) tocBoxHeight() int {
	return modalHeight(len(r.tocEntries()), r.transcriptHeight())
}

// tocBoxRect is the box position and size in frame coordinates.
func (r Model) tocBoxRect() (x, y, width, height int) {
	width, height = r.modalBoxWidth(), r.tocBoxHeight()
	x, y = r.modalRect(width, height)
	return x, y, width, height
}

// tocHeight is the number of chapter rows that fit below the box title.
func (r Model) tocHeight() int { return modalVisibleHeight(r.tocBoxHeight()) }

// tocBottom is the largest tocOffset that keeps the panel scrolled to
// its last chapter.
func (r Model) tocBottom() int { return modalBottom(len(r.tocEntries()), r.tocHeight()) }

// scrollTOC moves the table of contents viewport by delta rows,
// clamped to the scrollable range.
func (r *Model) scrollTOC(delta int) {
	if !r.fits() {
		return
	}
	r.tocOffset = scrollModalOffset(r.tocOffset, delta, r.tocBottom())
}

// tocKey handles keys while the table of contents is open. Esc closes
// it; navigation scrolls it; Enter jumps to the first visible chapter.
func (r *Model) tocKey(msg tea.KeyPressMsg) tea.Cmd {
	return scrollModalKey(r, msg, &r.tocOffset, r.tocHeight(), r.tocBottom(), func() tea.Cmd {
		return r.jumpToTOCEntry(r.tocOffset)
	})
}

// jumpToTOCEntry closes the panel and jumps to the chapter at index,
// or does nothing when the index is out of range.
func (r *Model) jumpToTOCEntry(index int) tea.Cmd {
	entries := r.tocEntries()
	if index < 0 || index >= len(entries) {
		return nil
	}
	r.tocOffset = -1
	return r.jumpToPage(r.firstPageForSection(entries[index].section))
}

// tocClick handles a click inside or outside the table of contents.
// Clicking a chapter jumps to its first page; the close button or a
// click outside closes the panel; other clicks inside leave it open.
// x, y are frame coordinates (terminal column minus the side margin).
func (r *Model) tocClick(x, y int) tea.Cmd {
	bx, by, bw, bh := r.tocBoxRect()
	if onModalClose(x, y, bx, by, bw) || outsideModal(x, y, bx, by, bw, bh) {
		r.tocOffset = -1
		return nil
	}
	return r.jumpToTOCEntry(r.tocOffset + y - by - 2)
}

// tocBox renders the table of contents window: a rounded, bordered box
// with a title and a close button (✕), centered over the transcript.
// The current chapter is highlighted; each entry occupies one row.
func (r Model) tocBox() []string {
	entries := r.tocEntries()
	start := min(r.tocOffset, max(0, len(entries)-r.tocHeight()))
	inner := modalInnerWidth(r.modalBoxWidth())
	body := []string{boxHeader("Table of contents", inner)}
	current, hasCurrent := r.currentSection()
	for _, entry := range entries[start:min(len(entries), start+r.tocHeight())] {
		label := ansi.Truncate(entry.label, inner, "…")
		if hasCurrent && current == entry.section {
			body = append(body, accent.Render(label))
		} else {
			body = append(body, dim.Render(label))
		}
	}
	return renderModalBox(body)
}

// overlayTOC splices the table of contents box over the transcript rows
// at its centered position.
func (r Model) overlayTOC(rows []string) []string {
	x, y, width, _ := r.tocBoxRect()
	return overlayBox(rows, r.tocBox(), x, y, width)
}
