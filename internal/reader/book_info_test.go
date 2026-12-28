package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestBookTitleClickOpensBookInfo(t *testing.T) {
	book := publication.Contents{
		Title: "Example", Author: "A. Writer",
		Metadata: publication.Metadata{Description: "A short description."},
		Sections: plainSections("A passage."),
	}
	r := New(book, sessions.State{}, DefaultSpeed)
	r.applyResize(80, 24)
	model, _ := r.Update(tea.MouseClickMsg{
		Button: tea.MouseLeft, X: paneMargin + responseIndent, Y: r.height - composerRows + 1,
	})
	view := ansi.Strip(model.View().Content)
	for _, want := range []string{"Book info", "Title:", "Author:", "Example", "A. Writer", "A short description."} {
		if !strings.Contains(view, want) {
			t.Errorf("book info is missing %q", want)
		}
	}
	infoRows, _ := model.(Model).bookInfoLayout()
	if strings.Index(infoRows[0], "Example") != strings.Index(infoRows[1], "A. Writer") {
		t.Errorf("book info values should align: %q / %q", infoRows[0], infoRows[1])
	}
	if strings.Contains(view, "Publisher:") {
		t.Error("book info should omit missing fields")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.(Model).infoOffset >= 0 {
		t.Error("Escape should close book info")
	}
}
