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
	wantWidth := max(ansi.StringWidth("Stop reading and exit?"), ansi.StringWidth("[q] Quit")+6+ansi.StringWidth("[Esc] Stay")) + 4
	if got := model.(Model).quitBoxWidth(); got != wantWidth {
		t.Fatalf("quit dialog width = %d, want content width %d", got, wantWidth)
	}
	for _, want := range []string{"╭", "Quit", "Stop reading and exit?", "[q] Quit", "[Esc] Stay", "✕"} {
		if !strings.Contains(view, want) {
			t.Fatalf("quit dialog should contain %q, got %q", want, view)
		}
	}
	// Esc stays in the book.
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd != nil || model.(Model).confirmQuit {
		t.Fatal("Esc should cancel the quit dialog")
	}
	// A second q confirms quitting.
	model, _ = model.Update(textKey("q"))
	if _, cmd = model.Update(textKey("q")); cmd == nil {
		t.Fatal("a second q should confirm quitting")
	}
	// Ctrl+C also opens and confirms the dialog on the second press.
	model = tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	model, cmd = model.Update(ctrlC)
	if cmd != nil || !model.(Model).confirmQuit {
		t.Fatal("Ctrl+C should open the quit dialog")
	}
	if _, cmd = model.Update(ctrlC); cmd == nil {
		t.Fatal("a second Ctrl+C should confirm quitting")
	}
	// Clicking Stay cancels.
	x, y, _, _ := model.(Model).quitBoxRect()
	model, cmd = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 16, Y: y + 3})
	if cmd != nil || model.(Model).confirmQuit {
		t.Fatal("clicking Stay should cancel the quit dialog")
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
