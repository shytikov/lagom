package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestBookTitleClickOpensBookInfo(t *testing.T) {
	book := epub.Book{
		Title: "Example", Author: "A. Writer",
		Metadata: epub.Metadata{Description: "A short description."},
		Sections: plainSections("A passage."),
	}
	r := New(book, sessions.State{}, DefaultSpeed)
	r.applyResize(80, 24)
	model, _ := r.Update(tea.MouseClickMsg{
		Button: tea.MouseLeft, X: paneMargin + responseIndent, Y: r.height - composerRows + 1,
	})
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"Book info", "Title: Example", "Author: A. Writer", "A short description."} {
		if !strings.Contains(view, want) {
			t.Errorf("book info is missing %q", want)
		}
	}
	if strings.Contains(view, "Publisher:") {
		t.Error("book info should omit missing fields")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.(Model).infoOffset >= 0 {
		t.Error("Escape should close book info")
	}
}
