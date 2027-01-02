package fb2

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenTracksQuoteRanges(t *testing.T) {
	bookPath := filepath.Join(t.TempDir(), "quote.fb2")
	data := `<FictionBook><description><title-info><book-title>Quotes</book-title></title-info></description><body><section><p>Before.</p><epigraph><p>Quoted passage.</p></epigraph><cite><p>Another quote.</p></cite><p>After.</p></section></body></FictionBook>`
	if err := os.WriteFile(bookPath, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	book, err := Open(bookPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(book.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(book.Sections))
	}
	section := book.Sections[0]
	if len(section.Quotes) != 2 {
		t.Fatalf("quotes = %#v, want epigraph and cite ranges", section.Quotes)
	}
	for i, want := range []string{"Quoted passage.", "Another quote."} {
		quote := section.Quotes[i]
		if got := section.Text[quote.Start:quote.End]; got != want {
			t.Errorf("quote %d = %q, want %q", i, got, want)
		}
	}
}
