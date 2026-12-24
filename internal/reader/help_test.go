package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestHelpFloatsAsBoxWithCloseButton(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("?"))
	view := ansi.Strip(model.View().Content)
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
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 2, Y: y + 2})
	if model.(Model).helpOffset < 0 {
		t.Fatal("clicking inside the help box should not close it")
	}
	// Clicking the ✕ close button closes it.
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + w - 2, Y: y + 1})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("clicking ✕ should close the help box")
	}

	// Reopen and close with x.
	model, _ = model.Update(textKey("?"))
	model, _ = model.Update(textKey("x"))
	if model.(Model).helpOffset >= 0 {
		t.Fatal("x should close the help box")
	}

	// Reopen and close by clicking outside the box.
	model, _ = model.Update(textKey("?"))
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: paneMargin, Y: 23})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("clicking outside the help box should close it")
	}
}

func TestModalMutesTranscript(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if strings.Contains(model.View().Content, "\x1b[2m") {
		t.Fatal("transcript should not be dimmed without a modal")
	}
	// The help window dims the transcript behind it, then restores it.
	model, _ = model.Update(textKey("?"))
	if !strings.Contains(model.View().Content, "\x1b[2m") {
		t.Fatal("opening help should dim the transcript")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if strings.Contains(model.View().Content, "\x1b[2m") {
		t.Fatal("closing help should restore the transcript")
	}
	// The quit dialog dims it too.
	model, _ = model.Update(textKey("q"))
	if !strings.Contains(model.View().Content, "\x1b[2m") {
		t.Fatal("opening the quit dialog should dim the transcript")
	}
}

func TestShortcutsScrollInNarrowPane(t *testing.T) {
	model := tea.Model(New(epub.Book{Title: "Example", Sections: plainSections("A page.", "Next page.")}, DefaultTokenRunes, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	model, _ = model.Update(textKey("?"))
	if view := ansi.Strip(model.View().Content); !strings.Contains(view, "Keyboard shortcuts") || !strings.Contains(view, "Space / ↓ / →") {
		t.Fatalf("opening help should show the first shortcuts, got %q", view)
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "q / Ctrl+C") || !strings.Contains(view, "Chapter 1 of 2") || !strings.Contains(view, "Example") {
		t.Fatalf("the final shortcuts, composer and status should be visible, got %q", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > minWidth {
			t.Fatalf("shortcuts exceeded the pane width: %q", line)
		}
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	r := model.(Model)
	if r.helpOffset >= 0 || r.current != 0 || !r.streaming {
		t.Fatal("leaving help should return to the current reading turn")
	}
}
