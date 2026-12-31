package reader

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (m *Model) openBookInfo() {
	m.closePanels()
	m.overlays.info.offset = 0
}

func (m Model) clickedBookTitle(x, y int) bool {
	if y != m.height-composerRows+1 || m.book.Title == "" {
		return false
	}
	label, _ := m.promptLabels()
	start := paneMargin + indentLength
	return x >= start && x < start+ansi.StringWidth(label)
}

func (m Model) bookInfoLayout() ([]string, overlayViewport) {
	width := overlayInnerWidth(m.frameWidth())
	metadata := m.book.Metadata
	fields := []struct{ label, value string }{
		{"Title", m.book.Title},
		{"Author", m.book.Author},
		{"Publisher", metadata.Publisher},
		{"Date", metadata.Date},
		{"Language", metadata.Language},
	}
	labelWidth := 0
	for _, field := range fields {
		if field.value != "" {
			labelWidth = max(labelWidth, ansi.StringWidth(field.label))
		}
	}
	var rows []string
	appendText := func(text string) {
		for line := range wrappedLines(text, width) {
			rows = append(rows, text[line.start:line.end])
		}
	}
	for _, field := range fields {
		if field.value == "" {
			continue
		}
		indent := labelWidth + 2
		if width <= indent {
			rows = append(rows, readerDimStyle.Render(field.label+":")+" "+field.value)
			continue
		}
		prefix := readerDimStyle.Render(field.label+":") + strings.Repeat(" ", labelWidth-ansi.StringWidth(field.label)+1)
		lineNumber := 0
		for line := range wrappedLines(field.value, width-indent) {
			if lineNumber == 0 {
				rows = append(rows, prefix+field.value[line.start:line.end])
			} else {
				rows = append(rows, strings.Repeat(" ", indent)+field.value[line.start:line.end])
			}
			lineNumber++
		}
	}
	if metadata.Description != "" {
		rows = append(rows, "")
		appendText(metadata.Description)
	}
	return rows, m.scrollableOverlay(len(rows))
}

func (m *Model) scrollBookInfo(delta int) {
	_, viewport := m.bookInfoLayout()
	m.overlays.info.offset = scrollOverlayOffset(m.overlays.info.offset, delta, viewport.lastOffset())
}

func (m Model) overlayBookInfo(rows []string) []string {
	body, viewport := m.bookInfoLayout()
	start, end := viewport.window(m.overlays.info.offset)
	return viewport.overlay(rows, body[start:end], m.palette())
}
