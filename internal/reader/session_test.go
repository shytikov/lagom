package reader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func sessionBook() epub.Book {
	paragraph := strings.TrimSpace(strings.Repeat("These words come from the book. ", 12))
	return epub.Book{Title: "Example", Sections: plainSections(
		strings.Repeat(paragraph+"\n\n", 12), "Second chapter.")}
}

func TestSessionRoundTripReplaysSavedPageAtDifferentSize(t *testing.T) {
	book := sessionBook()
	model := tea.Model(New(book, Session{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r := model.(Model)
	if r.current != 2 {
		t.Fatalf("expected to be on page 2, got %d", r.current)
	}
	r.finishStream()
	session := r.Session()
	if session.Version != sessionVersion || session.Section != 0 || session.Anchor != r.pages[2].start() {
		t.Fatalf("snapshot should record page 2's anchor, got %+v", session)
	}

	restored, cmd := New(book, session, session.Speed).Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	got := restored.(Model)
	page := got.pages[got.current]
	if got.current == 0 || page.section != session.Section || got.pageAnchor != session.Anchor ||
		page.start() > session.Anchor || page.end() < session.Anchor {
		t.Fatalf("replayed page should contain the saved position, got page %d at offset %d", got.current, got.pageAnchor)
	}
	if cmd == nil || !got.streaming || got.revealed != page.start() || got.speed != session.Speed {
		t.Fatalf("restored page should stream from its first line at %d tok/s, got offset %d and speed %d", session.Speed, got.revealed, got.speed)
	}
}

func TestRestoredSessionShowsSavedTime(t *testing.T) {
	localTime := time.Date(2020, 12, 25, 16, 45, 0, 0, time.Local)
	_, localOffset := localTime.Zone()
	savedAt := localTime.In(time.FixedZone("Saved time zone", localOffset+3600))
	book := sessionBook()
	session := Session{Version: sessionVersion, SavedAt: savedAt}
	model := tea.Model(New(book, session, InstantSpeed))

	model = applyWindowSize(model, 80, 20)
	if r := model.(Model); r.streaming || r.revealed != r.pages[r.current].end() {
		t.Fatal("restoring in instant mode should reveal the whole saved page immediately")
	}
	if view := ansi.Strip(model.View().Content); !strings.Contains(view, "⎿  session restored from 2020-12-25 16:45") {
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
			savedAt := restoredAt.Add(-test.age).UTC()
			got := ansi.Strip(restoreReceipt(savedAt, restoredAt, 80))
			if want := receiptPrefix + "session restored from " + test.want; got != want {
				t.Fatalf("restore receipt = %q, want %q", got, want)
			}
			narrow := ansi.Strip(restoreReceipt(savedAt, restoredAt, minWidth-2*paneMargin))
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
	for _, session := range []Session{{}, {Version: sessionVersion, Section: len(book.Sections)}} {
		model := applyWindowSize(New(book, session, InstantSpeed), 80, 20)
		if view := ansi.Strip(model.View().Content); strings.Contains(view, "session restored") {
			t.Fatalf("session %+v should start without a restore notice, got %q", session, view)
		}
	}
}

func TestSaveLoadSessionFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "session.json")
	session := Session{Version: sessionVersion, ID: "12121212", Book: "/books/one.epub",
		Section: 1, Anchor: 42, Revealed: 99, Speed: 75,
		PaceWords: 120, PaceElapsed: 30 * time.Second, CachePath: path}
	if err := SaveSession(path, session); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	loaded, ok := LoadSession(path)
	if !ok || loaded != session {
		t.Fatalf("LoadSession should round-trip, got %+v, %v", loaded, ok)
	}
	if _, ok := LoadSession(filepath.Join(t.TempDir(), "missing.json")); ok {
		t.Fatal("missing file should not load")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadSession(bad); ok {
		t.Fatal("malformed file should not load")
	}
	stale := session
	stale.Version = sessionVersion + 1
	if err := SaveSession(bad, stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadSession(bad); ok {
		t.Fatal("outdated version should not load")
	}
}

func TestLoadSessionIgnoresLegacyTokenRunes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	data := []byte(`{"version":1,"section":2,"anchor":42,"revealed":99,"speed":75,"tokenRunes":3}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	session, ok := LoadSession(path)
	if !ok || session.Section != 2 || session.Anchor != 42 || session.Revealed != 99 || session.Speed != 75 {
		t.Fatalf("legacy session lost its position or speed: %+v", session)
	}
}

func TestSessionStampsBookAndID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, []byte("book"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessionPath, err := SessionPath(path)
	if err != nil {
		t.Fatal(err)
	}
	model := tea.Model(New(sessionBook(), Session{Book: path, CachePath: sessionPath}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	session := model.(Model).Session()
	if session.Book != path {
		t.Fatalf("session.Book = %q, want %q", session.Book, path)
	}
	if session.ID != SessionID(sessionPath) || session.ID == "" {
		t.Fatalf("session.ID = %q, want %q", session.ID, SessionID(sessionPath))
	}
	if err := SaveSession(sessionPath, session); err != nil {
		t.Fatal(err)
	}
	loaded, ok := LoadSession(sessionPath)
	if !ok || loaded.Book != path || loaded.ID != session.ID {
		t.Fatalf("saved session should round-trip book and ID, got %+v, %v", loaded, ok)
	}
}

func TestRestoreSessionRejectsBadSection(t *testing.T) {
	book := sessionBook()
	bad := Session{Version: sessionVersion, Section: 99, Anchor: 0}
	model := tea.Model(New(book, bad, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if r := model.(Model); r.current != 0 || !r.streaming {
		t.Fatal("bad section should fall back to streaming the first page")
	}
}

func TestSessionPathChangesWhenFileChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, []byte("book"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := SessionPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("book, longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := SessionPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("changed file should get a different session path")
	}
}

func writeCacheSession(t *testing.T, name string, session Session) string {
	t.Helper()
	dir, err := sessionsDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := SaveSession(path, session); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindSessionByID(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LocalAppData", cache)
	prefix := "f" + strings.Repeat("1", 7) // 8 hex digits
	older := Session{Version: sessionVersion, ID: prefix, Book: "/books/older.epub", SavedAt: time.Now().Add(-time.Hour)}
	newer := Session{Version: sessionVersion, ID: prefix, Book: "/books/newer.epub", SavedAt: time.Now()}
	olderPath := writeCacheSession(t, prefix+"a"+strings.Repeat("0", 55)+".json", older)
	newerPath := writeCacheSession(t, prefix+"b"+strings.Repeat("0", 55)+".json", newer)

	if got, ok := FindSession(prefix); !ok || got.Book != newer.Book || got.CachePath != newerPath {
		t.Fatalf("FindSession(%q) = %+v, %v; want session at %q", prefix, got, ok, newerPath)
	}
	if _, ok := FindSession(strings.ToUpper(prefix)); !ok {
		t.Fatal("FindSession should accept an uppercase ID")
	}
	if _, ok := FindSession(strings.TrimSuffix(filepath.Base(olderPath), ".json")); !ok {
		t.Fatal("FindSession should accept a full hash filename")
	}
	if _, ok := FindSession("deadbeef"); ok {
		t.Fatal("unknown ID should not be found")
	}
	if _, ok := FindSession("not-hex!"); ok {
		t.Fatal("malformed ID should not be found")
	}
}

func TestSessionID(t *testing.T) {
	if got := SessionID("/x/" + strings.Repeat("ab", 32) + ".json"); got != "abababab" {
		t.Fatalf("SessionID = %q, want abababab", got)
	}
	if got := SessionID("/x/session.json"); got != "" {
		t.Fatalf("SessionID of non-hash name = %q, want empty", got)
	}
}

func TestEnterFinishesReplayingRestoredPage(t *testing.T) {
	book := epub.Book{Sections: plainSections("First page.", "Second page.")}
	model := tea.Model(New(book, Session{
		Version: sessionVersion, Revealed: len("First"),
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
	book := epub.Book{Sections: plainSections("First page.", "Second page.")}
	model := tea.Model(New(book, Session{CachePath: path}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)

	model, _ = model.Update(textKey("+"))
	saved, ok := LoadSession(path)
	if r := model.(Model); !ok || saved.Speed != 75 || saved.Section != 0 || r.current != 0 {
		t.Fatalf("speed change should save 75 tok/s on the first page, got %+v", saved)
	}

	model, _ = model.Update(textKey("-"))
	saved, ok = LoadSession(path)
	if !ok || saved.Speed != DefaultSpeed {
		t.Fatalf("speed change should save %d tok/s, got %+v", DefaultSpeed, saved)
	}
}

func TestSessionDoesNotOverwriteSavedPositionBeforeLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	saved := Session{Version: sessionVersion, Anchor: 10, Revealed: 20, CachePath: path}
	if err := SaveSession(path, saved); err != nil {
		t.Fatal(err)
	}
	model := tea.Model(New(sessionBook(), saved, DefaultSpeed))
	model = applyWindowSize(model, minWidth-1, minHeight)
	if saved, err := model.(Model).PersistSession(); saved || err != nil {
		t.Fatal("a reader without pages should not persist a session")
	}
	if got, ok := LoadSession(path); !ok || got != saved {
		t.Fatalf("saved position changed to %+v", got)
	}
}

func TestNarrowResizePreservesSavedProgress(t *testing.T) {
	text := strings.Repeat("These are widely spaced words. ", 25)
	book := epub.Book{Sections: plainSections(text)}
	model := tea.Model(New(book, Session{}, InstantSpeed))
	model = applyWindowSize(model, 120, 35)
	before := model.(Model).Session()
	model = applyWindowSize(model, minWidth, minHeight)
	r := model.(Model)
	if r.pages[r.current].end() >= before.Revealed {
		t.Fatal("test requires a page that shrinks on resize")
	}
	if after := r.Session(); after.Anchor != before.Anchor || after.Revealed != before.Revealed {
		t.Fatalf("resize changed saved position from %+v to %+v", before, after)
	}
}
