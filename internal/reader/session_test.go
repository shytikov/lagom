package reader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func sessionBook() publication.Contents {
	paragraph := strings.TrimSpace(strings.Repeat("These words come from the book. ", 12))
	return publication.Contents{Title: "Example", Sections: plainSections(
		strings.Repeat(paragraph+"\n\n", 12), "Second chapter.")}
}

func TestSessionShortcutTogglesPicker(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("A page.")}, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("s"))
	if model.(Model).overlays.picker.offset < 0 {
		t.Fatal("s should open the session picker")
	}
	model, _ = model.Update(textKey("s"))
	if model.(Model).overlays.picker.offset >= 0 {
		t.Fatal("s should close the session picker")
	}
}

func TestSessionPickerIgnoresRepeatedEnterWhileOpening(t *testing.T) {
	model := applyWindowSize(New(publication.Contents{Title: "Current", Sections: plainSections("A page.")}, sessions.State{}, InstantSpeed), 80, 20).(Model)
	model.overlays.picker.entries = []sessionEntry{{state: sessions.State{BookPath: filepath.Join(t.TempDir(), "book.epub")}, label: "saved book"}}
	model.overlays.picker.offset = 0

	cmd := model.sessionsKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || !model.overlays.picker.opening {
		t.Fatal("Enter should start one session load and mark the picker as opening")
	}
	openID := model.overlays.picker.openID
	if repeated := model.sessionsKey(tea.KeyPressMsg{Code: tea.KeyEnter}); repeated != nil {
		t.Fatal("repeated Enter should not start another session load")
	}

	model.sessionsKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.overlays.picker.opening || model.overlays.picker.offset >= 0 {
		t.Fatal("Escape should close the picker and cancel its pending open")
	}
	updated, _ := model.Update(sessionOpenedMsg{
		id: openID, book: publication.Contents{Title: "Stale", Sections: plainSections("Old page.")},
	})
	if got := updated.(Model); got.book.Title != "Current" {
		t.Fatalf("a canceled open replaced the current book with %q", got.book.Title)
	}
}

func TestOpeningSessionRejectsTicksFromReplacedReader(t *testing.T) {
	model := applyWindowSize(New(sessionBook(), sessions.State{}, DefaultSpeed), 80, 20).(Model)
	oldStreamID := model.streamID
	model.overlays.picker.opening = true
	model.overlays.picker.openID = 1
	updated, _ := model.Update(sessionOpenedMsg{
		id: 1, book: sessionBook(), session: sessions.State{Speed: DefaultSpeed},
	})
	reopened := updated.(Model)
	if reopened.streamID == oldStreamID {
		t.Fatalf("new reader reused pending stream ID %d", oldStreamID)
	}
	before := reopened.revealed
	updated, _ = reopened.Update(streamTickMsg(oldStreamID))
	if got := updated.(Model); got.revealed != before {
		t.Fatalf("old reader tick revealed text in reopened book: offset %d became %d", before, got.revealed)
	}
}

func TestSessionRoundTripReplaysSavedPageAtDifferentSize(t *testing.T) {
	book := sessionBook()
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = model.Update(textKey("p"))
	r := model.(Model)
	if r.current != 2 || !r.paperMode {
		t.Fatalf("expected page 2 in paper mode, got page %d with paper mode %t", r.current, r.paperMode)
	}
	r.finishStream()
	session := r.Session()
	if session.Version != sessions.Version || session.Section != 0 || session.Anchor != r.pages[2].start() || !session.PaperMode {
		t.Fatalf("snapshot should record page 2's anchor, got %+v", session)
	}

	restored, cmd := New(book, session, session.Speed).Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	got := restored.(Model)
	page := got.pages[got.current]
	if got.current == 0 || page.section != session.Section || got.pageAnchor != session.Anchor ||
		page.start() > session.Anchor || page.end() < session.Anchor {
		t.Fatalf("replayed page should contain the saved position, got page %d at offset %d", got.current, got.pageAnchor)
	}
	if cmd == nil || !got.streaming || got.revealed != page.start() || got.speed != session.Speed || !got.paperMode {
		t.Fatalf("restored page should stream from its first line at %d tok/s in paper mode, got offset %d, speed %d, paper mode %t", session.Speed, got.revealed, got.speed, got.paperMode)
	}
}

func TestSessionUsesArchivedPassageAtTranscriptScrollPosition(t *testing.T) {
	book := publication.Contents{Sections: plainSections(strings.Repeat("word ", 50), "Second passage.", "Current passage.")}
	model := applyWindowSize(New(book, sessions.State{}, InstantSpeed), 80, 10).(Model)
	model.stagePage(1)
	model.stagePage(1)
	if len(model.history) != 2 || model.historyTop >= 0 || len(model.history[0].rowStarts) < 2 {
		t.Fatalf("test requires two archived turns and a live page, got %d turns at history offset %d", len(model.history), model.historyTop)
	}

	model.historyTop = model.history[0].firstRow + 1
	session := model.Session()
	wantAnchor := model.history[0].rowStarts[1]
	if session.Section != model.history[0].section || session.Anchor != wantAnchor {
		t.Fatalf("reviewing an archived line should save its position, got section %d anchor %d; want section %d anchor %d",
			session.Section, session.Anchor, model.history[0].section, wantAnchor)
	}
	restored := applyWindowSize(New(book, session, InstantSpeed), 80, 10).(Model)
	if section, ok := restored.currentSection(); !ok || section != model.history[0].section || restored.pageAnchor != wantAnchor {
		t.Fatalf("reopening should resume at the reviewed passage, got section %d anchor %d, %t; want section %d anchor %d",
			section, restored.pageAnchor, ok, model.history[0].section, wantAnchor)
	}
}

func TestRestoredSessionShowsSavedTime(t *testing.T) {
	localTime := time.Date(2020, 12, 25, 16, 45, 0, 0, time.Local)
	_, localOffset := localTime.Zone()
	modifiedAt := localTime.In(time.FixedZone("Session file time zone", localOffset+3600))
	sessionPath := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(sessionPath, []byte(`{"version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sessionPath, modifiedAt, modifiedAt); err != nil {
		t.Fatal(err)
	}
	book := sessionBook()
	session := sessions.State{Version: sessions.Version, CachePath: sessionPath}
	model := tea.Model(New(book, session, InstantSpeed))

	model = applyWindowSize(model, 80, 20)
	if r := model.(Model); r.streaming || r.revealed != r.pages[r.current].end() {
		t.Fatal("restoring in instant mode should reveal the whole saved page immediately")
	}
	if view := ansi.Strip(model.View().Content); !strings.Contains(view, "⎿ session restored from 2020-12-25 16:45") {
		t.Fatalf("restored session should show the original save time, got %q", view)
	}

	model = applyWindowSize(model, minWidth, minHeight)
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "⎿ restored Dec 25 16:45") {
		t.Fatalf("restore notice should fit above the page at minimum size, got %q", view)
	}
	for _, row := range strings.Split(view, "\n") {
		if ansi.StringWidth(row) > minWidth {
			t.Fatalf("row exceeds %d cells: %q", minWidth, row)
		}
	}
}

func TestRestoreReceiptUsesLocalCalendarDays(t *testing.T) {
	local := time.FixedZone("Test zone", 3600)
	restoredAt := time.Date(2026, 12, 25, 1, 0, 0, 0, local)
	for _, test := range []struct {
		name string
		age  time.Duration
		want string
	}{
		{"just now", 10 * time.Second, "today, just now"},
		{"today", 15 * time.Minute, "today, 15m ago"},
		{"yesterday", 90 * time.Minute, "yesterday, 1h 30m ago"},
		{"older", 25*time.Hour + 15*time.Minute, "2026-12-23 23:45"},
	} {
		t.Run(test.name, func(t *testing.T) {
			modifiedAt := restoredAt.Add(-test.age).UTC()
			model := Model{
				sessionModifiedAt: modifiedAt,
				restoredAt:        restoredAt,
				width:             80 + 2*paneMargin,
			}
			got := ansi.Strip(model.restoreReceipt())
			if want := receiptPrefix + "session restored from " + test.want; got != want {
				t.Fatalf("restore receipt = %q, want %q", got, want)
			}
			model.width = minWidth
			narrow := ansi.Strip(model.restoreReceipt())
			if ansi.StringWidth(narrow) > minWidth-2*paneMargin {
				t.Fatalf("restore receipt exceeds the narrow frame: %q", narrow)
			}
			if test.name != "older" && !strings.Contains(narrow, test.want) {
				t.Fatalf("narrow restore receipt = %q, want %q", narrow, test.want)
			}
		})
	}
}

func TestFreshOrInvalidSessionHasNoRestoreNotice(t *testing.T) {
	book := sessionBook()
	for _, session := range []sessions.State{{}, {Version: sessions.Version, Section: len(book.Sections)}} {
		model := applyWindowSize(New(book, session, InstantSpeed), 80, 20)
		if view := ansi.Strip(model.View().Content); strings.Contains(view, "session restored") {
			t.Fatalf("session %+v should start without a restore notice, got %q", session, view)
		}
	}
}

func TestSessionStampsBookAndID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, []byte("book"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessionPath, err := sessions.Path(path)
	if err != nil {
		t.Fatal(err)
	}
	model := tea.Model(New(sessionBook(), sessions.State{BookPath: path, CachePath: sessionPath}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	session := model.(Model).Session()
	if session.BookPath != path {
		t.Fatalf("session.BookPath = %q, want %q", session.BookPath, path)
	}
	if session.ID != sessions.ID(sessionPath) || session.ID == "" {
		t.Fatalf("session.ID = %q, want %q", session.ID, sessions.ID(sessionPath))
	}
	if err := sessions.Save(sessionPath, session); err != nil {
		t.Fatal(err)
	}
	loaded, ok := sessions.Load(sessionPath)
	if !ok || loaded.BookPath != path || loaded.ID != session.ID {
		t.Fatalf("saved session should round-trip book and ID, got %+v, %v", loaded, ok)
	}
}

func TestRestoreSessionRejectsBadSection(t *testing.T) {
	book := sessionBook()
	bad := sessions.State{Version: sessions.Version, Section: 99, Anchor: 0}
	model := tea.Model(New(book, bad, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if r := model.(Model); r.current != 0 || !r.streaming {
		t.Fatal("bad section should fall back to streaming the first page")
	}
}

func TestEnterFinishesReplayingRestoredPage(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First page.", "Second page.")}
	model := tea.Model(New(book, sessions.State{
		Version: sessions.Version,
	}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	first := model.(Model)
	model, _ = model.Update(streamTickMsg(first.streamID))
	revealed := model.(Model).revealed
	model = applyWindowSize(model, 60, 16)
	if r := model.(Model); !r.streaming || revealed == 0 || r.revealed != revealed {
		t.Fatalf("resize should preserve the in-progress replay at offset %d, got %d", revealed, r.revealed)
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if r := model.(Model); r.current != 0 || r.revealed != len("First page.") {
		t.Fatalf("Enter should finish the restored page, got page %d at offset %d", r.current, r.revealed)
	}
}

func TestSpeedChangeSavesSessionBeforeNextPage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	book := publication.Contents{Sections: plainSections("First page.", "Second page.")}
	model := tea.Model(New(book, sessions.State{CachePath: path}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)

	model, _ = model.Update(textKey("+"))
	saved, ok := sessions.Load(path)
	if r := model.(Model); !ok || saved.Speed != 75 || saved.Section != 0 || r.current != 0 {
		t.Fatalf("speed change should save 75 tok/s on the first page, got %+v", saved)
	}

	model, _ = model.Update(textKey("-"))
	saved, ok = sessions.Load(path)
	if !ok || saved.Speed != DefaultSpeed {
		t.Fatalf("speed change should save %d tok/s, got %+v", DefaultSpeed, saved)
	}
}

func TestSessionDoesNotOverwriteSavedPositionBeforeLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	saved := sessions.State{Version: sessions.Version, Anchor: 10, CachePath: path}
	if err := sessions.Save(path, saved); err != nil {
		t.Fatal(err)
	}
	model := tea.Model(New(sessionBook(), saved, DefaultSpeed))
	model = applyWindowSize(model, minWidth-1, minHeight)
	if saved, err := model.(Model).PersistSession(); saved || err != nil {
		t.Fatal("a reader without pages should not persist a session")
	}
	if got, ok := sessions.Load(path); !ok || got != saved {
		t.Fatalf("saved position changed to %+v", got)
	}
}

func TestNarrowResizePreservesSavedProgress(t *testing.T) {
	text := strings.Repeat("These are widely spaced words. ", 25)
	book := publication.Contents{Sections: plainSections(text)}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 120, 35)
	reader := model.(Model)
	before := reader.Session()
	oldPageEnd := reader.pages[reader.current].end()
	model = applyWindowSize(model, minWidth, minHeight)
	r := model.(Model)
	if r.pages[r.current].end() >= oldPageEnd {
		t.Fatal("test requires a page that shrinks on resize")
	}
	if after := r.Session(); after.Anchor != before.Anchor {
		t.Fatalf("resize changed saved position from %+v to %+v", before, after)
	}
}

func TestReadingStartPreservesFrontMatterAndResume(t *testing.T) {
	book := publication.Contents{Sections: plainSections("Front matter.", "Chapter one."), StartSection: 1}
	for _, test := range []struct {
		session sessions.State
		want    int
	}{
		{sessions.State{}, 1},
		{sessions.State{Version: sessions.Version, Section: 0}, 0},
	} {
		r := New(book, test.session, InstantSpeed)
		r.applyResize(80, 24)
		if got, _ := r.currentSection(); got != test.want {
			t.Fatalf("starting section = %d, want %d", got, test.want)
		}
		if test.want == 1 {
			r.reviewAdjacentPage(-1)
			if got, _ := r.currentSection(); got != 0 {
				t.Fatal("front matter should remain reachable")
			}
		}
	}
}
