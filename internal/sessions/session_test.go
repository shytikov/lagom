package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveLoadSessionFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "session.json")
	session := State{Version: Version, ID: "12121212", BookPath: "/books/one.epub",
		Section: 1, Anchor: 42, Revealed: 99, Speed: 75, PaperMode: true,
		PaceWords: 120, PaceElapsed: 30 * time.Second, CachePath: path}
	if err := Save(path, session); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"savedAt"`) {
		t.Fatal("Save should use the session file timestamp instead of serializing savedAt")
	}
	loaded, ok := Load(path)
	if !ok || loaded != session {
		t.Fatalf("Load should round-trip, got %+v, %v", loaded, ok)
	}
	if _, ok := Load(filepath.Join(t.TempDir(), "missing.json")); ok {
		t.Fatal("missing file should not load")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load(bad); ok {
		t.Fatal("malformed file should not load")
	}
	stale := session
	stale.Version = Version + 1
	if err := Save(bad, stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load(bad); ok {
		t.Fatal("outdated version should not load")
	}
}

func TestLoadSessionIgnoresLegacyTokenRunes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	data := []byte(`{"version":2,"section":2,"anchor":42,"revealed":99,"speed":75,"tokenRunes":3,"savedAt":"2026-12-29T10:00:00Z"}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	session, ok := Load(path)
	if !ok || session.Section != 2 || session.Anchor != 42 || session.Revealed != 99 || session.Speed != 75 {
		t.Fatalf("legacy session lost its position or speed: %+v", session)
	}
}

func TestSessionPathChangesWhenFileChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, []byte("book"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Path(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("book, longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := Path(path)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("changed file should get a different session path")
	}
}

func writeCacheSession(t *testing.T, name string, session State) string {
	t.Helper()
	dir, err := sessionsDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := Save(path, session); err != nil {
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
	older := State{Version: Version, ID: prefix, BookPath: "/books/older.epub"}
	newer := State{Version: Version, ID: prefix, BookPath: "/books/newer.epub"}
	olderPath := writeCacheSession(t, prefix+"a"+strings.Repeat("0", 55)+".json", older)
	newerPath := writeCacheSession(t, prefix+"b"+strings.Repeat("0", 55)+".json", newer)
	now := time.Now()
	if err := os.Chtimes(olderPath, now, now); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newerPath, now.Add(time.Minute), now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	if got, ok := Find(prefix); !ok || got.BookPath != newer.BookPath || got.CachePath != newerPath {
		t.Fatalf("Find(%q) = %+v, %v; want session at %q", prefix, got, ok, newerPath)
	}
	if _, ok := Find(strings.ToUpper(prefix)); !ok {
		t.Fatal("Find should accept an uppercase ID")
	}
	if _, ok := Find(strings.TrimSuffix(filepath.Base(olderPath), ".json")); !ok {
		t.Fatal("Find should accept a full hash filename")
	}
	if _, ok := Find("deadbeef"); ok {
		t.Fatal("unknown ID should not be found")
	}
	if _, ok := Find("not-hex!"); ok {
		t.Fatal("malformed ID should not be found")
	}
}

func TestSessionID(t *testing.T) {
	if got := ID("/x/" + strings.Repeat("ab", 32) + ".json"); got != "abababab" {
		t.Fatalf("ID = %q, want abababab", got)
	}
	if got := ID("/x/session.json"); got != "" {
		t.Fatalf("ID of non-hash name = %q, want empty", got)
	}
}

func TestMostRecentlyModifiedUsesSessionFileTime(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LocalAppData", cache)

	makeSession := func(name string) State {
		t.Helper()
		bookPath := filepath.Join(cache, name)
		if err := os.WriteFile(bookPath, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		cachePath, err := Path(bookPath)
		if err != nil {
			t.Fatal(err)
		}
		session := State{Version: Version, ID: ID(cachePath), BookPath: bookPath, CachePath: cachePath}
		if err := Save(cachePath, session); err != nil {
			t.Fatal(err)
		}
		return session
	}

	now := time.Now()
	olderFileTime := makeSession("file-time-older.epub")
	newerFileTime := makeSession("file-time-newer.epub")
	if err := os.Chtimes(olderFileTime.CachePath, now, now); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newerFileTime.CachePath, now.Add(time.Minute), now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	got, ok := MostRecentlyModified()
	if !ok || got.BookPath != newerFileTime.BookPath {
		t.Fatalf("MostRecentlyModified() = %q, %v; want %q", got.BookPath, ok, newerFileTime.BookPath)
	}
}
