package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestQuitConfirmationDialog(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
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
	model = tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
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
	box := model.(Model).quitBoxRect()
	x, y := box.x, box.y
	model, cmd = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 16, Y: y + box.height - 2})
	if cmd != nil || model.(Model).confirmQuit {
		t.Fatal("clicking Stay should cancel the quit dialog")
	}
	// Reopen and confirm by clicking Quit.
	model = tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("q"))
	box = model.(Model).quitBoxRect()
	x, y = box.x, box.y
	if _, cmd = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 3, Y: y + box.height - 2}); cmd == nil {
		t.Fatal("clicking Quit should quit")
	}
}

func TestQuitDialogTabAndEnter(t *testing.T) {
	r := New(epub.Book{Sections: plainSections("A page.")}, sessions.State{}, InstantSpeed)
	r.applyResize(80, 24)
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	r.handleKey(textKey("q"))
	if cmd := r.handleKey(enter); cmd == nil {
		t.Fatal("Enter should activate Quit by default")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected quit command")
	}
	r.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	r.handleKey(textKey("q"))
	r.handleKey(tab)
	if cmd := r.handleKey(enter); cmd != nil || r.confirmQuit {
		t.Fatal("Tab then Enter should activate Stay")
	}
	r.handleKey(textKey("q"))
	r.handleKey(tab)
	r.handleKey(tab)
	cmd := r.handleKey(enter)
	if cmd == nil {
		t.Fatal("two Tabs should return focus to Quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected quit command")
	}
}

func TestQuitDialogFitsAndBlocksWheelAtMinimumSize(t *testing.T) {
	model := tea.Model(New(epub.Book{Sections: plainSections("First page.", "Second page.")}, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, minWidth, minHeight)
	model, _ = model.Update(textKey("q"))
	model, cmd := model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if r := model.(Model); r.current != 0 || !r.confirmQuit || cmd != nil {
		t.Fatal("wheel should leave the page and quit dialog in place")
	}
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "[q] Quit") || !strings.Contains(view, "[Esc] Stay") {
		t.Fatalf("quit dialog lost a button: %q", view)
	}
	for _, row := range strings.Split(view, "\n") {
		if ansi.StringWidth(row) > minWidth {
			t.Fatalf("quit dialog exceeds terminal width: %q", row)
		}
	}
}
