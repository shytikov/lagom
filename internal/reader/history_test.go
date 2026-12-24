package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestHistoryScrollsWithoutTurningPages(t *testing.T) {
	sections := []string{"First section.", "Second section.", "Third section."}
	model := tea.Model(New(Config{Speed: DefaultSpeed, Book: epub.Book{Title: "Example title", Author: "Example author", Sections: plainSections(sections...)}}))
	update := func(msg tea.Msg) Model {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			model = applyWindowSize(model, size.Width, size.Height)
			return model.(Model)
		}
		model, _ = model.Update(msg)
		return model.(Model)
	}

	r := update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if view := ansi.Strip(r.View().Content); !strings.Contains(view, "Example title") || !strings.Contains(view, "Example author") {
		t.Fatalf("the opening transcript should identify the book, got %q", view)
	}
	update(tea.KeyPressMsg{Code: tea.KeyEnter})
	update(tea.KeyPressMsg{Code: tea.KeyEnter})
	r = update(tea.KeyPressMsg{Code: tea.KeyEnter})
	view := ansi.Strip(r.View().Content)
	if !strings.Contains(view, "Second section.") || !strings.Contains(view, "Third section.") || !strings.Contains(view, "Example title · Example author") {
		t.Fatalf("earlier responses and the composer should be visible with the current page, got %q", view)
	}
	update(tea.WindowSizeMsg{Width: 80, Height: 10})
	r = update(tea.KeyPressMsg{Code: tea.KeyHome})
	if view := ansi.Strip(r.View().Content); len(r.history) == 0 || !strings.Contains(view, "Example title") ||
		strings.Contains(view, "Third section.") {
		t.Fatalf("scrolling up should show earlier responses and keep the composer visible, got %q", view)
	}
	update(textKey("?"))
	r = update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.historyTop != 0 || !strings.Contains(ansi.Strip(r.View().Content), "Example title") {
		t.Fatal("closing shortcuts should retain the transcript scroll position")
	}

	update(tea.WindowSizeMsg{Width: 32, Height: 5})
	r = update(tea.WindowSizeMsg{Width: 32, Height: 10})
	for _, line := range strings.Split(r.View().Content, "\n") {
		if ansi.StringWidth(line) > 32 {
			t.Fatalf("history line exceeds the resized terminal width: %q", line)
		}
	}
	r = update(tea.KeyPressMsg{Code: tea.KeyEnd})
	view = ansi.Strip(r.View().Content)
	if r.historyTop >= 0 || r.current != 2 || !strings.Contains(view, "Third section.") || !strings.Contains(view, "Example title") {
		t.Fatal("End should scroll back to the current reading page")
	}
}

func TestPageTurnArchivesFinishedPage(t *testing.T) {
	model := tea.Model(New(Config{Speed: DefaultSpeed, Book: epub.Book{Title: "Example", Sections: plainSections("First section.", "Second section.")}}))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	r := model.(Model)
	model, _ = model.Update(streamTickMsg(r.streamID))
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r = model.(Model)
	if len(r.history) != 1 || r.history[0].startedAt.IsZero() || r.history[0].text != "First section." {
		t.Fatalf("turning pages should finish and archive the complete current page, got %+v", r.history)
	}
}

func TestMouseWheelReviewsHistoryAndStreamsNextPage(t *testing.T) {
	model := tea.Model(New(Config{Speed: DefaultSpeed, Book: epub.Book{
		Title:    "Example",
		Sections: plainSections("First page.", "Second page.", "Third page."),
	}}))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	model, cmd := model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	r := model.(Model)
	if cmd == nil || !r.streaming || r.current != 1 {
		t.Fatal("wheel down at the live turn should start streaming the next page")
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	model, _ = model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	r = model.(Model)
	if r.historyTop < 0 || r.current != 1 || r.streaming {
		t.Fatal("wheel up should scroll back through history without turning pages")
	}

	model, _ = model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	r = model.(Model)
	if r.historyTop >= 0 || r.current != 1 {
		t.Fatal("wheel down while reviewing history should return to the live turn first")
	}
	model, cmd = model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	r = model.(Model)
	if cmd == nil || !r.streaming || r.current != 2 {
		t.Fatal("wheel down at the live turn should start streaming the following page")
	}
}
