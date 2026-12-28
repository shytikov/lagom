package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/reader"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestResumeHintMatchesPiStyle(t *testing.T) {
	want := "To resume this session:\nlagom -session 12121212"
	if got := resumeHint("/cache/lagom/sessions/12121212abcdef.json"); got != want {
		t.Fatalf("resumeHint = %q, want %q", got, want)
	}
	if got := resumeHint(""); got != "" {
		t.Fatalf("resumeHint without a session path = %q, want empty", got)
	}
	if got := resumeHint("/cache/lagom/sessions/session.json"); got != "" {
		t.Fatalf("resumeHint without a usable ID = %q, want empty", got)
	}
}

func TestResolveSessionRejectsUnknownID(t *testing.T) {
	if _, err := sessions.Resolve("zzzzzzzz"); err == nil || !strings.Contains(err.Error(), "no saved session") {
		t.Fatalf("sessions.Resolve error = %v, want no-saved-session error", err)
	}
}

func isolateCache(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LocalAppData", cache)
	return cache
}

func TestRunRejectsExtraArgumentsWithLastBook(t *testing.T) {
	dir := isolateCache(t)
	bookPath := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(bookPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	sessions.RememberBook(bookPath)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run([]string{"first.epub", "second.epub"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr = %q", code, stderr.String())
	}
}

func TestResolveSessionRejectsChangedBook(t *testing.T) {
	dir := isolateCache(t)
	bookPath := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(bookPath, []byte("first edition"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := sessions.Path(bookPath)
	if err != nil {
		t.Fatal(err)
	}
	saved := reader.New(publication.Contents{}, sessions.State{BookPath: bookPath, CachePath: path}, reader.DefaultSpeed).Session()
	if err := sessions.Save(path, saved); err != nil {
		t.Fatal(err)
	}
	got, err := sessions.Resolve(saved.ID)
	if err != nil || got.CachePath != path || got.BookPath != bookPath {
		t.Fatalf("sessions.Resolve(%q) = %q, %q, %v", saved.ID, got.BookPath, got.CachePath, err)
	}
	if err := os.WriteFile(bookPath, []byte("new edition with more text"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Resolve(saved.ID); err == nil || !strings.Contains(err.Error(), "has changed") {
		t.Fatalf("sessions.Resolve for changed book = %v, want changed-book error", err)
	}
}

func TestSessionForBookPreservesOnlyMatchingSavedPosition(t *testing.T) {
	bookPath := filepath.Join(isolateCache(t), "book.epub")
	if err := os.WriteFile(bookPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fresh := sessions.ForBook(bookPath)
	if fresh.CachePath == "" || fresh.BookPath != bookPath || fresh.Version != 0 {
		t.Fatalf("fresh session should identify the book and its cache file, got %+v", fresh)
	}
	saved := reader.New(publication.Contents{}, fresh, 75).Session()
	saved.Anchor, saved.Revealed = 42, 99

	// Older saves may omit the source path.
	saved.BookPath = ""
	if err := sessions.Save(fresh.CachePath, saved); err != nil {
		t.Fatal(err)
	}
	loaded := sessions.ForBook(bookPath)
	if loaded.BookPath != bookPath || loaded.CachePath != fresh.CachePath || loaded.Speed != 75 || loaded.Revealed != 99 {
		t.Fatalf("legacy session lost the book path, position, or speed: %+v", loaded)
	}

	saved.BookPath = filepath.Join(filepath.Dir(bookPath), "other.epub")
	if err := sessions.Save(fresh.CachePath, saved); err != nil {
		t.Fatal(err)
	}
	if got := sessions.ForBook(bookPath); got != fresh {
		t.Fatalf("session for a different book should fall back to a fresh session, got %+v", got)
	}
}
