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
	model := tea.Model(New(epub.Book{Title: "Example title", Author: "Example author", Sections: plainSections(sections...)}, Session{}, DefaultSpeed))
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
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("First section.", "Second section.")}, Session{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	r := model.(Model)
	model, _ = model.Update(streamTickMsg(r.streamID))
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r = model.(Model)
	if len(r.history) != 1 || r.history[0].startedAt.IsZero() || r.history[0].text != "First section." {
		t.Fatalf("turning pages should finish and archive the complete current page, got %+v", r.history)
	}
}

func TestMouseWheelStaysWithinExistingTranscript(t *testing.T) {
	model := tea.Model(New(epub.Book{
		Title:    "Example",
		Sections: plainSections("First page.", "Second page.", "Third page."),
	}, Session{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 10)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	live := model.(Model)
	if live.current != 1 || !live.streaming {
		t.Fatal("test requires a page streaming between two other pages")
	}

	wheel := func(button tea.MouseButton) Model {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = model.Update(tea.MouseWheelMsg{Button: button})
		r := model.(Model)
		if cmd != nil || r.current != live.current || r.streamID != live.streamID ||
			r.streaming != live.streaming || r.revealed != live.revealed || len(r.history) != len(live.history) {
			t.Fatalf("wheel input changed the reading turn: page %d, stream %d, revealed %d", r.current, r.streamID, r.revealed)
		}
		return r
	}

	for range 10 {
		if r := wheel(tea.MouseWheelDown); r.historyTop != -1 {
			t.Fatalf("wheel down at the live page should keep following it, got offset %d", r.historyTop)
		}
	}
	if r := wheel(tea.MouseWheelUp); r.historyTop < 0 {
		t.Fatal("wheel up should scroll back through existing history")
	}
	for range 10 {
		wheel(tea.MouseWheelUp)
	}
	if r := model.(Model); r.historyTop != 0 {
		t.Fatalf("wheel up should stop at the beginning, got offset %d", r.historyTop)
	}
	for range 10 {
		wheel(tea.MouseWheelDown)
	}
	if r := model.(Model); r.historyTop != -1 {
		t.Fatalf("wheel down should stop at the live page, got offset %d", r.historyTop)
	}
}
