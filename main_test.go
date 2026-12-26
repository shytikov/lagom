package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/epub"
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

func TestOpenBookReadsStandardInputAsPlainText(t *testing.T) {
	book, err := openBook("-", strings.NewReader("  First line.\r\n\r\nSecond\tline.\x00  "))
	if err != nil {
		t.Fatal(err)
	}
	if book.Title != "Standard input" {
		t.Fatalf("title = %q, want Standard input", book.Title)
	}
	if len(book.Sections) != 1 || book.Sections[0].Text != "First line.\n\nSecond line." {
		t.Fatalf("sections = %#v, want one normalized text section", book.Sections)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("input failed")
}

func TestOpenBookReportsStandardInputReadError(t *testing.T) {
	if _, err := openBook("-", failingReader{}); err == nil || !strings.Contains(err.Error(), "read standard input") {
		t.Fatalf("openBook error = %v, want wrapped stdin read error", err)
	}
}

func TestOpenBookRejectsEmptyStandardInput(t *testing.T) {
	for _, input := range []string{"", " \t\r\n ", "\x00\x01"} {
		if _, err := openBook("-", strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "standard input has no readable text") {
			t.Errorf("openBook(%q) error = %v, want empty-input error", input, err)
		}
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
	book := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(book, nil, 0600); err != nil {
		t.Fatal(err)
	}
	sessions.RememberBook(book)
	var stderr bytes.Buffer
	if code := run([]string{"first.epub", "second.epub"}, strings.NewReader(""), &stderr); code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr = %q", code, stderr.String())
	}
}

func TestResolveSessionRejectsChangedBook(t *testing.T) {
	dir := isolateCache(t)
	book := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(book, []byte("first edition"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := sessions.Path(book)
	if err != nil {
		t.Fatal(err)
	}
	saved := reader.New(epub.Book{}, sessions.State{BookPath: book, CachePath: path}, reader.DefaultSpeed).Session()
	if err := sessions.Save(path, saved); err != nil {
		t.Fatal(err)
	}
	got, err := sessions.Resolve(saved.ID)
	if err != nil || got.CachePath != path || got.BookPath != book {
		t.Fatalf("sessions.Resolve(%q) = %q, %q, %v", saved.ID, got.BookPath, got.CachePath, err)
	}
	if err := os.WriteFile(book, []byte("new edition with more text"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Resolve(saved.ID); err == nil || !strings.Contains(err.Error(), "has changed") {
		t.Fatalf("sessions.Resolve for changed book = %v, want changed-book error", err)
	}
}

func TestSessionForBookPreservesOnlyMatchingSavedPosition(t *testing.T) {
	book := filepath.Join(isolateCache(t), "book.epub")
	if err := os.WriteFile(book, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fresh := sessions.ForBook(book)
	if fresh.CachePath == "" || fresh.BookPath != book || fresh.Version != 0 {
		t.Fatalf("fresh session should identify the book and its cache file, got %+v", fresh)
	}
	saved := reader.New(epub.Book{}, fresh, 75).Session()
	saved.Anchor, saved.Revealed = 42, 99

	// Older saves may omit the source path.
	saved.BookPath = ""
	if err := sessions.Save(fresh.CachePath, saved); err != nil {
		t.Fatal(err)
	}
	loaded := sessions.ForBook(book)
	if loaded.BookPath != book || loaded.CachePath != fresh.CachePath || loaded.Speed != 75 || loaded.Revealed != 99 {
		t.Fatalf("legacy session lost the book path, position, or speed: %+v", loaded)
	}

	saved.BookPath = filepath.Join(filepath.Dir(book), "other.epub")
	if err := sessions.Save(fresh.CachePath, saved); err != nil {
		t.Fatal(err)
	}
	if got := sessions.ForBook(book); got != fresh {
		t.Fatalf("session for a different book should fall back to a fresh session, got %+v", got)
	}
}
