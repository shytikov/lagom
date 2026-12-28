package reader

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestSearchDialogUsesCompactModalLayout(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("Search me.")}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 24)
	model, _ = model.Update(textKey("/"))
	r := model.(Model)
	box := r.searchBoxRect()
	if box.width >= r.modalBoxWidth() {
		t.Fatalf("search dialog width = %d, want compact width below %d", box.width, r.modalBoxWidth())
	}
	if box.height != r.quitBoxRect().height {
		t.Fatalf("search dialog height = %d, want quit dialog height %d", box.height, r.quitBoxRect().height)
	}
	view := ansi.Strip(r.View().Content)
	for _, want := range []string{"Search book", "❯ █", "[Enter] Find", "Esc"} {
		if !strings.Contains(view, want) {
			t.Fatalf("search dialog should contain %q, got %q", want, view)
		}
	}
}

func TestCtrlFOpensBookSearch(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("Search me.")}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	if !model.(Model).search.open {
		t.Fatal("Ctrl+F should open book search")
	}
}

func TestSearchNavigatesMatchesAcrossChapters(t *testing.T) {
	sections := plainSections("Before QUIET [x], then quiet [x].", "Another Quiet\n[x] here.")
	model := tea.Model(New(publication.Contents{Sections: sections}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("/"))
	model, _ = model.Update(textKey("q"))
	if r := model.(Model); !r.search.open || r.confirmQuit || r.search.draft != "q" {
		t.Fatalf("q should type into the search box, got %+v", r.search)
	}
	model, _ = model.Update(tea.PasteMsg{Content: "uiet [x]"})
	expect := func(key tea.KeyPressMsg, section int, text string) {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = model.Update(key)
		if cmd == nil {
			t.Fatal("search should schedule a lookup")
		}
		model, _ = model.Update(cmd())
		r := model.(Model)
		hit := r.search.match
		if r.search.open || r.streaming || r.pages[r.current].section != section || hit.section != section {
			t.Fatalf("search should show the matching page immediately, got page %d and hit %+v", r.current, hit)
		}
		if got := strings.Index(sections[section].Text, text); hit.start != got || hit.end != got+len(text) {
			t.Fatalf("match = %+v, want %q at offset %d", hit, text, got)
		}
		if r.pace.words != 0 {
			t.Fatalf("search jumps should leave reading pace alone, got %+v", r.pace)
		}
		if text == "QUIET [x]" && !strings.Contains(r.View().Content, Model{}.palette().accent.Reverse(true).Render(text)) {
			t.Fatal("the current match should be highlighted")
		}
	}

	expect(tea.KeyPressMsg{Code: tea.KeyEnter}, 0, "QUIET [x]")
	expect(textKey("n"), 0, "quiet [x]")
	expect(textKey("n"), 1, "Quiet\n[x]")
	expect(textKey("n"), 0, "QUIET [x]")
	expect(textKey("N"), 1, "Quiet\n[x]")
	expect(textKey("N"), 0, "quiet [x]")
}

func TestSearchMissAndCanceledLookupKeepReadingPosition(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("Page one.", "Page two.")}, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, minWidth, minHeight)
	model, _ = model.Update(textKey("/"))
	model, _ = model.Update(tea.PasteMsg{Content: strings.Repeat("界", 40)})
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("search should schedule a lookup")
	}
	model, _ = model.Update(cmd())
	if view := ansi.Strip(model.View().Content); !strings.Contains(view, "No matches") {
		t.Fatalf("search should report that no matches were found, got %q", view)
	}
	for _, row := range strings.Split(model.View().Content, "\n") {
		if ansi.StringWidth(row) > minWidth {
			t.Fatalf("search box exceeds %d cells: %q", minWidth, row)
		}
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	model, _ = model.Update(tea.PasteMsg{Content: "two"})
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("edited query should schedule a new lookup")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	result := cmd().(searchResultMsg)
	if result.found {
		t.Fatal("canceled worker still found the matching passage")
	}
	model, _ = model.Update(result)
	if r := model.(Model); r.search.open || r.current != 0 {
		t.Fatalf("canceling a pending lookup should keep the reader on page one, got page %d", r.current)
	}
}

func TestSearchKeepsMatchInViewAfterReflow(t *testing.T) {
	text := strings.Repeat("Ordinary words fill this passage. ", 20) + "Find this sentence. " + strings.Repeat("More words follow. ", 20)
	model := tea.Model(New(publication.Contents{Sections: plainSections(text)}, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("/"))
	model, _ = model.Update(tea.PasteMsg{Content: "find this"})
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("search should schedule a lookup")
	}
	model, _ = model.Update(cmd())
	model = applyWindowSize(model, minWidth, minHeight)
	r := model.(Model)
	current := r.pages[r.current]
	if hit := r.search.match; hit.start < current.start() || hit.start >= current.end() || r.pageAnchor != hit.start {
		t.Fatalf("reflow should keep the match on the visible page, got %+v on %+v", hit, current)
	}
}

func TestShrinkWithSearchOpenAllowsQuit(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("A passage.")}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("/"))
	model = applyWindowSize(model, minWidth-1, minHeight)
	model, _ = model.Update(textKey("q"))
	if !model.(Model).confirmQuit {
		t.Fatal("the compact view's quit key was swallowed by the hidden search field")
	}
	_, cmd := model.Update(textKey("q"))
	if cmd == nil {
		t.Fatal("second q should confirm quitting")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected quit command")
	}
}
