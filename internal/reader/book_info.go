package reader

import "github.com/charmbracelet/x/ansi"

func (r *Model) openBookInfo() {
	r.helpOffset = -1
	r.tocOffset = -1
	r.sessionOffset = -1
	r.infoOffset = 0
}

func (r Model) clickedBookTitle(x, y int) bool {
	if y != r.height-composerRows+1 || r.book.Title == "" {
		return false
	}
	label, _ := r.promptLabels(r.frameWidth())
	start := paneMargin + responseIndent
	return x >= start && x < start+ansi.StringWidth(label)
}

func (r Model) bookInfoLayout() ([]string, modalViewport) {
	width := modalInnerWidth(r.modalBoxWidth())
	metadata := r.book.Metadata
	fields := []struct{ label, value string }{
		{"Title", r.book.Title},
		{"Author", r.book.Author},
		{"Publisher", metadata.Publisher},
		{"Date", metadata.Date},
		{"Language", metadata.Language},
	}
	var rows []string
	appendText := func(text string) {
		for line := range wrappedLines(text, width) {
			rows = append(rows, text[line.start:line.end])
		}
	}
	for _, field := range fields {
		if field.value != "" {
			appendText(field.label + ": " + field.value)
		}
	}
	if metadata.Description != "" {
		rows = append(rows, "")
		appendText(metadata.Description)
	}
	return rows, r.scrollableModal(len(rows))
}

func (r *Model) scrollBookInfo(delta int) {
	_, viewport := r.bookInfoLayout()
	r.infoOffset = scrollModalOffset(r.infoOffset, delta, viewport.lastOffset())
}

func (r Model) overlayBookInfo(rows []string) []string {
	body, viewport := r.bookInfoLayout()
	start, end := viewport.window(r.infoOffset)
	return viewport.overlay(rows, "Book info", body[start:end])
}
