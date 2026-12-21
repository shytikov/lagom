package reader

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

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
