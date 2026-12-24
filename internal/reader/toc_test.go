package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestTableOfContentsJumpsToChapter(t *testing.T) {
	book := epub.Book{Title: "Example", Sections: plainSections(
		"First section.", "Second section.", "Third section.")}
	model := tea.Model(New(book, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if len(model.(Model).pages) != 3 {
		t.Fatalf("pages = %d, want one per section", len(model.(Model).pages))
	}
	model, _ = model.Update(textKey("t"))
	r := model.(Model)
	if r.tocOffset < 0 {
		t.Fatal("t should open the table of contents")
	}
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"╭", "Table of contents", "✕", "Chapter 1 of 3", "Chapter 2 of 3", "Chapter 3 of 3"} {
		if !strings.Contains(view, want) {
			t.Fatalf("table of contents should contain %q, got %q", want, view)
		}
	}
	if lines := strings.Split(view, "\n"); len(lines) != 24 {
		t.Fatalf("table of contents overlay should keep %d rows, got %d", 24, len(lines))
	}
	// Clicking the third chapter jumps to its first page and closes.
	x, y, _, _ := r.tocBoxRect()
	model, cmd := model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 2, Y: y + 2 + 2})
	r = model.(Model)
	if r.tocOffset >= 0 {
		t.Fatal("clicking a chapter should close the table of contents")
	}
	if r.pages[r.current].section != 2 {
		t.Fatalf("current section = %d, want 2 after clicking Chapter 3", r.pages[r.current].section)
	}
	if cmd == nil {
		t.Fatal("jumping to a chapter should start streaming it")
	}
	// Esc closes, and clicking outside closes too.
	model, _ = model.Update(textKey("t"))
	if model.(Model).tocOffset < 0 {
		t.Fatal("t should reopen the table of contents")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.(Model).tocOffset >= 0 {
		t.Fatal("Esc should close the table of contents")
	}
	model, _ = model.Update(textKey("t"))
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: paneMargin, Y: 23})
	if model.(Model).tocOffset >= 0 {
		t.Fatal("clicking outside the box should close the table of contents")
	}
}

func TestTableOfContentsUsesHeadings(t *testing.T) {
	book := epub.Book{Sections: []epub.Section{
		{Text: "Opening Chapter", Headings: []epub.Heading{{Start: 0, End: len("Opening Chapter"), Level: 1}}},
		{Text: "Body text."},
	}}
	model := tea.Model(New(book, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("t"))
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "Opening Chapter") || !strings.Contains(view, "Chapter 2 of 2") {
		t.Fatalf("table of contents should use headings and fall back to numbers, got %q", view)
	}
}
