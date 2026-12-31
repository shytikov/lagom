package reader

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	bov "github.com/madicen/bubble-overlay"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestHelpFloatsAsDraggableWindowWithCloseButton(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("?"))
	model, _ = model.Update(textKey("?"))
	if model.(Model).helpOffset >= 0 {
		t.Fatal("? should toggle the shortcuts panel closed")
	}
	model, _ = model.Update(textKey("?"))
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"╭", "Keyboard shortcuts", "×", bov.CloseButtonGlyph, "Space / PgDn"} {
		if !strings.Contains(view, want) {
			t.Fatalf("floating help box should contain %q, got %q", want, view)
		}
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "Space / PgDn") && (!strings.Contains(line, "│ Space / PgDn") || !strings.HasSuffix(strings.TrimRight(line, " "), "│")) {
			t.Fatalf("help body should stay inside the window frame, got %q", line)
		}
	}
	if lines := strings.Split(view, "\n"); len(lines) != 24 {
		t.Fatalf("help overlay should keep %d rows, got %d", 24, len(lines))
	}
	r := model.(Model)
	box := r.helpBoxRect()
	x, y := box.x, box.y

	// Clicking inside the box leaves it open.
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + paneMargin + 2, Y: y + 2})
	if model.(Model).helpOffset < 0 {
		t.Fatal("clicking inside the help box should not close it")
	}
	// Clicking the custom close glyph closes the dialog.
	closeX, closeY := -1, -1
	for row, line := range strings.Split(view, "\n") {
		if column := strings.Index(line, "×"); column >= 0 {
			closeX, closeY = column+1, row
			break
		}
	}
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: closeX, Y: closeY})
	if model.(Model).helpOffset >= 0 {
		t.Fatal("clicking the custom close glyph should close the help box")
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

func TestHelpWindowCanBeDragged(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(textKey("?"))
	findTitle := func(content string) (int, int) {
		for y, line := range strings.Split(ansi.Strip(content), "\n") {
			if x := strings.Index(line, "Keyboard shortcuts"); x >= 0 {
				return x, y
			}
		}
		return -1, -1
	}
	beforeX, beforeY := findTitle(model.View().Content)
	if beforeX < 0 {
		t.Fatal("help title not found")
	}
	model, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: beforeX + 2, Y: beforeY})
	model, _ = model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: beforeX + 8, Y: beforeY + 2})
	model, _ = model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: beforeX + 8, Y: beforeY + 2})
	afterX, afterY := findTitle(model.View().Content)
	if afterX != beforeX+6 || afterY != beforeY+2 {
		t.Fatalf("drag moved help title from (%d,%d) to (%d,%d)", beforeX, beforeY, afterX, afterY)
	}
}

func TestModalMutesTranscript(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m := model.(Model)
	m.finishStream()
	model = m
	before := model.View().Content
	// Opening a modal changes the transcript's styling (and adds the
	// box); closing it restores the original view exactly.
	model, _ = model.Update(textKey("?"))
	if got := model.View().Content; got == before {
		t.Fatal("opening a modal should restyle the transcript")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := model.View().Content; got != before {
		t.Fatalf("closing the modal should restore the view, got %q, want %q", got, before)
	}
}

func TestMuteRowsRestylesWithoutRewriting(t *testing.T) {
	dimStyle := readerDimStyle
	prompt := "❯ A Sample Book • Ada Reader"
	rows := []string{"\x1b[1;31mhello\x1b[0m", "", "plain", prompt}
	muteRows(rows)
	if rows[0] == "\x1b[1;31mhello\x1b[0m" || ansi.Strip(rows[0]) != "hello" {
		t.Fatalf("muteRows should restyle the first row, got %q", rows[0])
	}
	if rows[1] != "" {
		t.Fatalf("muteRows should leave empty rows alone, got %q", rows[1])
	}
	if rows[2] == "plain" || ansi.Strip(rows[2]) != "plain" {
		t.Fatalf("muteRows should restyle plain rows, got %q", rows[2])
	}
	if rows[3] != dimStyle.Bold(true).Render(prompt) {
		t.Fatalf("muteRows should keep prompt rows bold, got %q", rows[3])
	}
}

func TestMuteRowsStylesReceiptPrefix(t *testing.T) {
	model := Model{width: 17 + 2*paneMargin}
	model.appendTurnETA(&readingTurn{finishChapterIn: time.Minute, finishBookIn: 90 * time.Minute})
	rows := model.historyLines
	if len(rows) < 2 {
		t.Fatalf("test requires a wrapped ETA, got %q", rows)
	}
	plain := make([]string, len(rows))
	for i, row := range rows {
		plain[i] = ansi.Strip(row)
	}
	muteRows(rows)
	for i, row := range rows {
		want := readerDimStyle.Render(plain[i])
		if i == 0 {
			want = readerReceiptStyle.Render(plain[i])
		}
		if row != want {
			t.Errorf("muted ETA row %d = %q, want %q", i, row, want)
		}
	}
}

func TestShortcutsScrollInNarrowPane(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("A page.", "Next page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	model, _ = model.Update(textKey("?"))
	if view := ansi.Strip(model.View().Content); !strings.Contains(view, "Keyboard shortcuts") || !strings.Contains(view, "Space / PgDn") {
		t.Fatalf("opening help should show the first shortcuts, got %q", view)
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "Ctrl+C") || !strings.Contains(view, "Chapter 1 of 2") || !strings.Contains(view, "Example") {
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
