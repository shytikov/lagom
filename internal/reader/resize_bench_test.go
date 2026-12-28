package reader

import (
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func BenchmarkLongParagraphResize(b *testing.B) {
	book := publication.Contents{Sections: plainSections(strings.Repeat("A long passage with a complete sentence. ", 4000))}
	newReader := func() Model {
		r := New(book, sessions.State{}, InstantSpeed)
		r.applyResize(80, 24)
		for range 24 {
			r.stagePage(1)
		}
		return r
	}
	b.Run("Wrap", func(b *testing.B) {
		for b.Loop() {
			wrapParagraphs(book.Sections, 74)
		}
	})
	b.Run("Height", func(b *testing.B) {
		r := newReader()
		for b.Loop() {
			r.applyResize(80, 49-r.height)
		}
	})
	b.Run("Transcript", func(b *testing.B) {
		r := newReader()
		for b.Loop() {
			r.layoutHistory()
		}
	})
}
