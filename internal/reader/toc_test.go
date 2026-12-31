package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestTableOfContentsJumpsToChapter(t *testing.T) {
	book := publication.Contents{Title: "Example", Sections: plainSections(
		"First section.", "Second section.", "Third section.")}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if len(model.(Model).pages) != 3 {
		t.Fatalf("pages = %d, want one per section", len(model.(Model).pages))
	}
	model, _ = model.Update(textKey("t"))
	r := model.(Model)
	if r.overlays.toc.offset < 0 {
		t.Fatal("t should open the table of contents")
	}
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"╭", "Chapter 1 of 3", "Chapter 2 of 3", "Chapter 3 of 3"} {
		if !strings.Contains(view, want) {
			t.Fatalf("table of contents should contain %q, got %q", want, view)
		}
	}
	if lines := strings.Split(view, "\n"); len(lines) != 24 {
		t.Fatalf("table of contents overlay should keep %d rows, got %d", 24, len(lines))
	}
	// Clicking the third chapter jumps to its first page and closes.
	targetX, targetY := -1, -1
	for row, line := range strings.Split(view, "\n") {
		if column := strings.Index(line, "Chapter 3 of 3"); column >= 0 {
			targetX, targetY = column+2, row
			break
		}
	}
	model, cmd := model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: targetX, Y: targetY})
	r = model.(Model)
	if r.overlays.toc.offset >= 0 {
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
	if model.(Model).overlays.toc.offset < 0 {
		t.Fatal("t should reopen the table of contents")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.(Model).overlays.toc.offset >= 0 {
		t.Fatal("Esc should close the table of contents")
	}
	model, _ = model.Update(textKey("t"))
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: paneMargin, Y: 23})
	if model.(Model).overlays.toc.offset >= 0 {
		t.Fatal("clicking outside the box should close the table of contents")
	}
}

func TestTableOfContentsUsesHeadings(t *testing.T) {
	book := publication.Contents{Sections: []publication.Section{
		{Text: "Opening Chapter", Headings: []publication.Heading{{Start: 0, End: len("Opening Chapter"), Level: 1}}},
		{Text: "Body text."},
	}}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("t"))
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "Opening Chapter") || !strings.Contains(view, "Chapter 2 of 2") {
		t.Fatalf("table of contents should use headings and fall back to numbers, got %q", view)
	}
}

func TestTableOfContentsIgnoresBordersAndReturnsToLiveView(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First.", "Second.", "Third.", "Fourth.")}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, minWidth, minHeight)
	model, _ = model.Update(textKey("g"))
	model, _ = model.Update(textKey("t"))
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r := model.(Model)
	box := r.tocViewport().box
	x := box.x + paneMargin + 2
	model, _ = model.Update(tea.MouseClickMsg{X: x, Y: box.y + 1, Button: tea.MouseLeft})
	if r = model.(Model); r.current != 0 || r.overlays.toc.offset != 0 || r.overlays.toc.selected != 1 {
		t.Fatal("clicking the header should leave the table of contents open")
	}
	model, _ = model.Update(tea.MouseClickMsg{X: x, Y: box.y + box.height - 1, Button: tea.MouseLeft})
	if r = model.(Model); r.current != 0 || r.overlays.toc.offset != 0 || r.overlays.toc.selected != 1 {
		t.Fatal("clicking the bottom border should leave the table of contents open")
	}
	model, _ = model.Update(tea.MouseClickMsg{X: x, Y: box.y + overlayBodyRow + 1, Button: tea.MouseLeft})
	if r = model.(Model); r.current != 1 || r.historyTop >= 0 || r.overlays.toc.offset >= 0 {
		t.Fatal("clicking a chapter should return to the live view at that chapter")
	}
}

func TestMultilineHeadingKeepsChapterLabelOnOneRow(t *testing.T) {
	text := "First line\nSecond line"
	book := publication.Contents{Sections: []publication.Section{{Text: text, Headings: []publication.Heading{{Start: 0, End: len(text), Level: 1}}}}}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("t"))
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "First line Second line") || len(strings.Split(view, "\n")) != 20 {
		t.Fatalf("the table of contents and footer need single-line labels: %q", view)
	}
}

func TestFooterChapterClick(t *testing.T) {
	r := New(publication.Contents{Sections: plainSections("First section.")}, sessions.State{}, DefaultSpeed)
	r.applyResize(80, 24)
	start := paneMargin + indentLength
	end := start + ansi.StringWidth(r.chapterLabel())
	for _, x := range []int{start - 1, start, end - 1, end} {
		model, _ := r.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: r.height - 1})
		if open := model.(Model).overlays.toc.offset >= 0; open != (start <= x && x < end) {
			t.Errorf("footer click at column %d: contents open = %v", x, open)
		}
	}
}

func TestSessionLabelClick(t *testing.T) {
	r := New(publication.Contents{Sections: plainSections("First.", "Second.")}, sessions.State{ID: "deadbeef"}, DefaultSpeed)
	r.applyResize(80, 24)
	r.jumpToPage(1, true)
	label := r.sessionLabel()
	if label == "" {
		t.Fatal("expected a visible session label")
	}
	end := paneMargin + r.frameWidth()
	start := end - ansi.StringWidth(label)
	for _, x := range []int{start - 1, start, end - 1, end} {
		model, _ := r.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: r.height - composerRows + 1})
		got := model.(Model)
		if wantOpen := start <= x && x < end; (got.overlays.picker.offset >= 0) != wantOpen {
			t.Errorf("unexpected session picker state at column %d: offset %d", x, got.overlays.picker.offset)
		}
	}
}

func TestTOCEnterOpensSelectedChapter(t *testing.T) {
	r := New(publication.Contents{Sections: plainSections("First.", "Second.", "Third.")}, sessions.State{}, InstantSpeed)
	r.applyResize(80, 24)
	r.jumpToPage(1, true)
	r.openTOC()
	if r.overlays.toc.selected != 1 {
		t.Fatal("expected current chapter to be selected")
	}
	r.tocKey(tea.KeyPressMsg{Code: tea.KeyDown})
	r.tocKey(tea.KeyPressMsg{Code: tea.KeyUp})
	r.tocKey(tea.KeyPressMsg{Code: tea.KeyUp})
	if r.current != 1 {
		t.Fatal("moving selection changed reading position")
	}
	r.tocKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if r.current != 0 || r.overlays.toc.offset >= 0 {
		t.Fatal("Enter should open the selected chapter and close the list")
	}
}
