package main

import (
	"errors"
	"strings"
	"testing"
)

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
