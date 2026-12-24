package main

import (
	"errors"
	"strings"
	"testing"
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

func TestSessionBookPathRejectsUnknownID(t *testing.T) {
	if _, err := sessionBookPath("zzzzzzzz"); err == nil || !strings.Contains(err.Error(), "no saved session") {
		t.Fatalf("sessionBookPath error = %v, want no-saved-session error", err)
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
