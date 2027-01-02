package reader

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestBookBoundaryShortcutsNavigatePages(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First page.", "Middle page.", "Last page.")}
	model := applyWindowSize(New(book, sessions.State{}, InstantSpeed), 80, 20).(Model)
	model.jumpToPage(len(model.pages)-1, true)

	for _, key := range []tea.KeyPressMsg{textKey("g"), tea.KeyPressMsg{Code: tea.KeyHome}} {
		updated, _ := model.Update(key)
		model = updated.(Model)
		if model.current != 0 {
			t.Fatalf("%q should navigate to the first book page, got page %d", key.String(), model.current)
		}
	}
	for _, key := range []tea.KeyPressMsg{textKey("G"), {Code: tea.KeyEnd}} {
		updated, _ := model.Update(key)
		model = updated.(Model)
		if model.current != len(model.pages)-1 {
			t.Fatalf("%q should navigate to the last book page, got page %d", key.String(), model.current)
		}
	}
}

func TestHistoryScrollsWithoutTurningPages(t *testing.T) {
	sections := []string{"First section.", "Second section.", "Third section."}
	model := tea.Model(New(publication.Contents{Title: "Example title", Author: "Example author", Sections: plainSections(sections...)}, sessions.State{}, DefaultSpeed))
	update := func(msg tea.Msg) Model {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			model = applyWindowSize(model, size.Width, size.Height)
			return model.(Model)
		}
		model, _ = model.Update(msg)
		return model.(Model)
	}

	r := update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if view := ansi.Strip(r.View().Content); !strings.Contains(view, "Example title") || !strings.Contains(view, "Example author") {
		t.Fatalf("the opening transcript should identify the book, got %q", view)
	}
	update(tea.KeyPressMsg{Code: tea.KeyEnter})
	update(tea.KeyPressMsg{Code: tea.KeyEnter})
	r = update(tea.KeyPressMsg{Code: tea.KeyEnter})
	view := ansi.Strip(r.View().Content)
	if !strings.Contains(view, "Second section.") || !strings.Contains(view, "Third section.") || !strings.Contains(view, "Example title • Example author") {
		t.Fatalf("earlier responses and the composer should be visible with the current page, got %q", view)
	}
	update(tea.WindowSizeMsg{Width: 80, Height: 10})
	r = update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if view := ansi.Strip(r.View().Content); len(r.history) == 0 || !strings.Contains(view, "Example title") ||
		strings.Contains(view, "Third section.") {
		t.Fatalf("scrolling up should show earlier responses and keep the composer visible, got %q", view)
	}
	historyTop := r.historyTop
	update(textKey("?"))
	r = update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.historyTop != historyTop || !strings.Contains(ansi.Strip(r.View().Content), "Example title") {
		t.Fatal("closing shortcuts should retain the transcript scroll position")
	}

	update(tea.WindowSizeMsg{Width: 32, Height: 5})
	r = update(tea.WindowSizeMsg{Width: 32, Height: 10})
	for _, line := range strings.Split(r.View().Content, "\n") {
		if ansi.StringWidth(line) > 32 {
			t.Fatalf("history line exceeds the resized terminal width: %q", line)
		}
	}
	r = update(tea.KeyPressMsg{Code: tea.KeyEnd})
	view = ansi.Strip(r.View().Content)
	if r.historyTop >= 0 || r.current != 2 || !strings.Contains(view, "Third section.") || !strings.Contains(view, "Example title") {
		t.Fatal("End should scroll back to the current reading page")
	}
}

func TestPageTurnArchivesFinishedPage(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("First section.", "Second section.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	r := model.(Model)
	model, _ = model.Update(streamTickMsg(r.streamID))
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r = model.(Model)
	if len(r.history) != 1 || r.history[0].startedAt.IsZero() || r.history[0].text != "First section." {
		t.Fatalf("turning pages should finish and archive the complete current page, got %+v", r.history)
	}
}

func TestMouseWheelStaysWithinExistingTranscript(t *testing.T) {
	model := tea.Model(New(publication.Contents{
		Title:    "Example",
		Sections: plainSections("First page.", "Second page.", "Third page."),
	}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 10)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	live := model.(Model)
	if live.current != 1 || !live.streaming {
		t.Fatal("test requires a page streaming between two other pages")
	}

	wheel := func(button tea.MouseButton) Model {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = model.Update(tea.MouseWheelMsg{Button: button})
		r := model.(Model)
		if cmd != nil || r.current != live.current || r.streamID != live.streamID ||
			r.streaming != live.streaming || r.revealed != live.revealed || len(r.history) != len(live.history) {
			t.Fatalf("wheel input changed the reading turn: page %d, stream %d, revealed %d", r.current, r.streamID, r.revealed)
		}
		return r
	}

	for range 10 {
		if r := wheel(tea.MouseWheelDown); r.historyTop != -1 {
			t.Fatalf("wheel down at the live page should keep following it, got offset %d", r.historyTop)
		}
	}
	if r := wheel(tea.MouseWheelUp); r.historyTop < 0 {
		t.Fatal("wheel up should scroll back through existing history")
	}
	for range 10 {
		wheel(tea.MouseWheelUp)
	}
	if r := model.(Model); r.historyTop != 0 {
		t.Fatalf("wheel up should stop at the beginning, got offset %d", r.historyTop)
	}
	for range 10 {
		wheel(tea.MouseWheelDown)
	}
	if r := model.(Model); r.historyTop != -1 {
		t.Fatalf("wheel down should stop at the live page, got offset %d", r.historyTop)
	}
}

func TestPreviousPageReusesArchivedTextAfterResize(t *testing.T) {
	section := strings.Repeat("Ordinary words fill this passage. ", 12) + "Archived tail."
	book := publication.Contents{Sections: plainSections(section, "Live chapter.")}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model = applyWindowSize(model, minWidth, minHeight)
	live := model.(Model)
	if len(live.history) != 1 || live.pages[live.current].section != 1 || live.pages[live.current-1].start() == 0 {
		t.Fatal("test requires a prior turn that reflows into multiple pages")
	}

	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	review := model.(Model)
	if cmd != nil || review.historyTop != review.history[0].firstRow || review.current != live.current ||
		review.streamID != live.streamID || len(review.history) != len(live.history) {
		t.Fatal("Up should scroll to the start of the archived turn without starting another stream")
	}
	if view := ansi.Strip(review.View().Content); !strings.HasPrefix(view, "  ● Ordinary words") {
		t.Fatalf("the archived passage should be on screen, got %q", view)
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if r := model.(Model); r.historyTop != -1 || r.current != live.current {
		t.Fatal("End should return to the same live page")
	}
}

func TestArrowKeysJumpToExactTurnStarts(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First turn.\nMore of the first turn.", "Second turn.\nMore of the second turn.", "Live turn.")}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 30)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	for _, step := range []struct {
		key     rune
		heading string
	}{
		{tea.KeyLeft, "Second turn."},
		{tea.KeyUp, "First turn."},
		{tea.KeyLeft, "First turn."},
		{tea.KeyRight, "Second turn."},
		{tea.KeyLeft, "First turn."},
		{tea.KeyDown, "Second turn."},
	} {
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyPressMsg{Code: step.key})
		r := model.(Model)
		firstRow := strings.SplitN(ansi.Strip(model.View().Content), "\n", 2)[0]
		if cmd != nil || r.current != 2 || r.historyTop < 0 || firstRow != "  ● "+step.heading {
			t.Fatalf("key %v should place %q at the top of history, got %q", step.key, step.heading, firstRow)
		}
	}

	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if r := model.(Model); cmd != nil || r.current != 2 || r.historyTop != -1 {
		t.Fatal("Down from the last archived turn should return to the existing live page")
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	model, _ = model.Update(textKey("h"))
	if r := model.(Model); r.historyTop != r.history[0].firstRow {
		t.Fatal("h should match Left and jump to the previous turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if r := model.(Model); r.historyTop != r.history[1].firstRow {
		t.Fatal("Down should return to the next archived turn")
	}
	model, _ = model.Update(textKey("k"))
	if r := model.(Model); r.historyTop != r.history[0].firstRow {
		t.Fatal("k should match Up and jump to the previous turn")
	}
	model, _ = model.Update(textKey("l"))
	if r := model.(Model); r.historyTop != r.history[1].firstRow {
		t.Fatal("l should match Right and jump to the next turn")
	}
	model, _ = model.Update(textKey("j"))
	if r := model.(Model); r.historyTop != -1 {
		t.Fatal("j should match Down and return to the live turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if r := model.(Model); r.historyTop != r.history[1].firstRow {
		t.Fatal("Page Up should match Up and revisit the previous turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if r := model.(Model); r.historyTop != r.history[0].firstRow {
		t.Fatal("Backspace should match Up and revisit the previous turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if r := model.(Model); r.historyTop != r.history[1].firstRow {
		t.Fatal("Page Down should move to the next archived turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if r := model.(Model); r.historyTop != -1 {
		t.Fatal("Page Down should match Down and return to the live turn")
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	if r := model.(Model); r.historyTop != -1 {
		t.Fatal("Space should match Down and return to the live turn")
	}
}

func TestProgressBarsFollowReviewedTurns(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First turn.", "Second turn.", "Live turn.")}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 30)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	live := model.(Model)
	if live.readingPercent() != 100 || live.chapterPercent() != 100 {
		t.Fatalf("live progress = book %d%%, chapter %d%%, want both complete", live.readingPercent(), live.chapterPercent())
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	previous := model.(Model)
	if previous.readingPercent() >= live.readingPercent() || previous.chapterPercent() != 100 {
		t.Fatalf("reviewing previous completed turn should move book progress back and show its chapter complete: book %d%%, chapter %d%%", previous.readingPercent(), previous.chapterPercent())
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	earliest := model.(Model)
	if earliest.readingPercent() >= previous.readingPercent() {
		t.Fatalf("reviewing the earliest turn should move book progress back again: %d%% after %d%%", earliest.readingPercent(), previous.readingPercent())
	}
}

func TestVimKeysAliasArrowNavigationOnLiveTurn(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First turn.", "Middle turn.", "Last turn.")}
	base := func() Model {
		model := tea.Model(New(book, sessions.State{}, InstantSpeed))
		model = applyWindowSize(model, 80, 30)
		model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		return model.(Model)
	}
	apply := func(model Model, key tea.KeyPressMsg) Model {
		updated, _ := model.Update(key)
		return updated.(Model)
	}
	for _, keys := range []struct {
		arrow tea.KeyPressMsg
		alias tea.KeyPressMsg
	}{
		{tea.KeyPressMsg{Code: tea.KeyLeft}, textKey("h")},
		{tea.KeyPressMsg{Code: tea.KeyLeft}, textKey("k")},
		{tea.KeyPressMsg{Code: tea.KeyRight}, textKey("j")},
		{tea.KeyPressMsg{Code: tea.KeyRight}, textKey("l")},
		{tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyBackspace}},
		{tea.KeyPressMsg{Code: tea.KeyRight}, tea.KeyPressMsg{Code: tea.KeySpace}},
		{tea.KeyPressMsg{Code: tea.KeyRight}, tea.KeyPressMsg{Code: tea.KeyPgDown}},
		{tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyPgUp}},
	} {
		arrow := apply(base(), keys.arrow)
		alias := apply(base(), keys.alias)
		if arrow.current != alias.current || arrow.historyTop != alias.historyTop || arrow.revealed != alias.revealed {
			t.Errorf("%q should match %q: arrow=(page %d, history %d, revealed %d), alias=(page %d, history %d, revealed %d)",
				keys.alias.String(), keys.arrow.String(), arrow.current, arrow.historyTop, arrow.revealed,
				alias.current, alias.historyTop, alias.revealed)
		}
	}
}

func TestPreviousPageStreamsWhenMissingFromTranscript(t *testing.T) {
	book := publication.Contents{Sections: plainSections("Previous chapter.", "Saved chapter.")}
	model := tea.Model(New(book, sessions.State{Version: sessions.Version, Section: 1}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if r := model.(Model); cmd == nil || !r.streaming || r.current != 0 || r.historyTop != -1 || len(r.history) != 0 {
		t.Fatal("Up should open the missing previous page in a fresh transcript")
	}
}

func TestForwardArrowsReuseArchivedNextPageFromLiveView(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First page.", "Next archived page.", "Third page.")}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	for _, key := range []rune{tea.KeyDown, tea.KeyDown} {
		model, _ = model.Update(tea.KeyPressMsg{Code: key})
	}
	live := model.(Model)
	live.selectPage(0, time.Now())
	live.finishStream()
	live.historyTop = -1
	if live.current != 0 || live.historyTop != -1 {
		t.Fatal("test requires returning to the first live page")
	}
	for _, key := range []rune{tea.KeyDown, tea.KeyRight} {
		review, cmd := live.Update(tea.KeyPressMsg{Code: key})
		r := review.(Model)
		if cmd != nil || r.current != live.current || r.streamID != live.streamID || len(r.history) != len(live.history) {
			t.Fatalf("key %v should reuse the archived next turn without starting a stream or adding history", key)
		}
		if view := ansi.Strip(r.View().Content); !strings.HasPrefix(view, "  ● Next archived page.") {
			t.Fatalf("the archived next turn should start at the top after key %v, got %q", key, view)
		}
	}
}

func TestUpAtOldestTurnRestartsTranscriptInBookOrder(t *testing.T) {
	book := publication.Contents{Sections: plainSections("Earlier page.", "Oldest archived page.", "Later live page.")}
	model := tea.Model(New(book, sessions.State{Version: sessions.Version, Section: 1}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if r := model.(Model); cmd != nil || len(r.history) != 1 || r.historyTop != r.history[0].firstRow {
		t.Fatal("the first Up should visit the oldest archived turn")
	}

	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	r := model.(Model)
	if cmd == nil || !r.streaming || r.current != 0 || r.historyTop != -1 || len(r.history) != 0 || !r.restoredAt.IsZero() {
		t.Fatal("the next Up should clear the transcript and stream the earlier page")
	}
	if view := ansi.Strip(r.View().Content); strings.Contains(view, "Oldest archived page.") || strings.Contains(view, "session restored") {
		t.Fatalf("the old transcript should be gone, got %q", view)
	}

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r = model.(Model)
	if r.current != 1 || len(r.history) != 1 || r.history[0].section != 0 || r.history[0].text != "Earlier page." {
		t.Fatal("reading forward should rebuild history in book order")
	}
}

func TestETAReceiptFitsFrame(t *testing.T) {
	const width = 17
	model := Model{width: width + 2*paneMargin}
	model.appendTurnETA(&readingTurn{finishChapterIn: 30 * time.Minute, finishBookIn: time.Hour})
	rows := model.historyLines
	for _, row := range rows {
		if got := ansi.StringWidth(row); got > width {
			t.Fatalf("receipt width %d exceeds frame width %d: %q", got, width, row)
		}
	}
}
