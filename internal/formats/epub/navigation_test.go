package epub

import (
	"strings"
	"testing"
)

func TestAliceStartsAtChapterOne(t *testing.T) {
	book, err := Open("../../../alice-in-wonderland.epub")
	if err != nil {
		t.Fatal(err)
	}
	if book.StartSection <= 0 || book.StartSection >= len(book.Sections) {
		t.Fatalf("expected the marked contents to precede the reading start, got %d", book.StartSection)
	}
	section := book.Sections[book.StartSection]
	if len(section.Headings) == 0 || !strings.HasPrefix(section.Text, "CHAPTER I.\nDown the Rabbit-Hole") {
		t.Fatalf("expected Chapter I, got %.100q", section.Text)
	}
}
