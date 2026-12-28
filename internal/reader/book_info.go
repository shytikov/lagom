package reader

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (m *Model) openBookInfo() {
	m.helpOffset = -1
	m.tocOffset = -1
	m.sessionOffset = -1
	m.infoOffset = 0
}

func (m Model) clickedBookTitle(x, y int) bool {
	if y != m.height-composerRows+1 || m.book.Title == "" {
		return false
	}
	label, _ := m.promptLabels(m.frameWidth(), m.palette())
	start := paneMargin + responseIndent
	return x >= start && x < start+ansi.StringWidth(label)
}

func (m Model) bookInfoLayout() ([]string, modalViewport) {
	palette := m.palette()
	width := modalInnerWidth(m.modalBoxWidth())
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
	appendText := func(text string, dimmed bool) {
		for line := range wrappedLines(text, width) {
			value := text[line.start:line.end]
			if dimmed {
				value = palette.dim.Render(value)
			}
			rows = append(rows, value)
		}
	}
	for _, field := range fields {
		if field.value == "" {
			continue
		}
		indent := labelWidth + 2
		if width <= indent {
			appendText(field.label+": "+field.value, false)
			continue
		}
		prefix := field.label + ":" + strings.Repeat(" ", labelWidth-ansi.StringWidth(field.label)+1)
		lineNumber := 0
		for line := range wrappedLines(field.value, width-indent) {
			if lineNumber == 0 {
				rows = append(rows, prefix+palette.dim.Render(field.value[line.start:line.end]))
			} else {
				rows = append(rows, strings.Repeat(" ", indent)+palette.dim.Render(field.value[line.start:line.end]))
			}
			lineNumber++
		}
	}
	if metadata.Description != "" {
		rows = append(rows, "")
		appendText(metadata.Description, true)
	}
	return rows, m.scrollableModal(len(rows))
}

func (m *Model) scrollBookInfo(delta int) {
	_, viewport := m.bookInfoLayout()
	m.infoOffset = scrollModalOffset(m.infoOffset, delta, viewport.lastOffset())
}

func (m Model) overlayBookInfo(rows []string) []string {
	body, viewport := m.bookInfoLayout()
	start, end := viewport.window(m.infoOffset)
	return viewport.overlay(rows, "Book info", body[start:end], m.palette())
}
