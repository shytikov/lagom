package reader

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestHelpFloatsAsBoxWithCloseButton(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	view := ansi.Strip(model.View())
	for _, want := range []string{"╭", "Keyboard shortcuts", "✕", "Space / ↓ / →"} {
		if !strings.Contains(view, want) {
			t.Fatalf("floating help box should contain %q, got %q", want, view)
		}
	}
	if lines := strings.Split(view, "\n"); len(lines) != 24 {
		t.Fatalf("help overlay should keep %d rows, got %d", 24, len(lines))
	}
	r := model.(Model)
	x, y, w, _ := r.helpBoxRect()

	// Clicking inside the box leaves it open.
	model, _ = model.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x + paneMargin + 2, Y: y + 2})
	if model.(Model).helpOffset < 0 {
		t.Fatal("clicking inside the help box should not close it")
	}
	// Clicking the ✕ close button closes it.
	model, _ = model.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x + paneMargin + w - 2, Y: y + 1})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("clicking ✕ should close the help box")
	}

	// Reopen and close with x.
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("x should close the help box")
	}

	// Reopen and close by clicking outside the box.
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	model, _ = model.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: paneMargin, Y: 23})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("clicking outside the help box should close it")
	}
}

func TestShortcutsScrollInNarrowPane(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if view := ansi.Strip(model.View()); !strings.Contains(view, "Keyboard shortcuts") || !strings.Contains(view, "Space / ↓ / →") {
		t.Fatalf("opening help should show the first shortcuts, got %q", view)
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnd})
	view := ansi.Strip(model.View())
	if !strings.Contains(view, "q / Ctrl+C") || !strings.Contains(view, "50 tok/s") || !strings.Contains(view, "Example") {
		t.Fatalf("the final shortcuts, composer and status should be visible, got %q", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > minWidth {
			t.Fatalf("shortcuts exceeded the pane width: %q", line)
		}
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	r := model.(Model)
	if r.helpOffset >= 0 || r.current != 0 || !r.streaming {
		t.Fatal("leaving help should return to the current reading turn")
	}
}
