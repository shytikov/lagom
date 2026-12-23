package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestQuitConfirmationDialog(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, cmd := model.Update(textKey("q"))
	if cmd != nil {
		t.Fatal("q should open the confirmation dialog, not quit")
	}
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"╭", "Quit", "Stop reading and exit?", "[y] Quit", "[n] Stay", "✕"} {
		if !strings.Contains(view, want) {
			t.Fatalf("quit dialog should contain %q, got %q", want, view)
		}
	}
	// n cancels.
	model, cmd = model.Update(textKey("n"))
	if cmd != nil || model.(Model).confirmQuit {
		t.Fatal("n should cancel the quit dialog")
	}
	// A second q only reopens; it must not quit.
	model, cmd = model.Update(textKey("q"))
	if cmd != nil {
		t.Fatal("reopening the dialog should not quit")
	}
	// Clicking Stay cancels.
	x, y, _, _ := model.(Model).quitBoxRect()
	model, cmd = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 16, Y: y + 3})
	if cmd != nil || model.(Model).confirmQuit {
		t.Fatal("clicking Stay should cancel the quit dialog")
	}
	// Reopen and confirm with Enter.
	model, _ = model.Update(textKey("q"))
	if _, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil {
		t.Fatal("Enter should confirm quitting")
	}
	// Reopen and confirm by clicking Quit.
	model = tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("q"))
	x, y, _, _ = model.(Model).quitBoxRect()
	if _, cmd = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 3, Y: y + 3}); cmd == nil {
		t.Fatal("clicking Quit should quit")
	}
}
