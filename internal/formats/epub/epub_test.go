package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/publication"
)

func TestOpenBookUsesSpineOrder(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "sample.epub")
	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	archive := zip.NewWriter(file)
	entries := []struct{ name, content string }{
		{"meta-inf/Container.XML", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="Book/PACKAGE.OPF"/></rootfiles></container>`},
		{"Book/package.opf", `<package xmlns="http://www.idpf.org/2007/opf">
			<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
				<dc:title>  A &amp; B  </dc:title><dc:creator>  Author Name  </dc:creator>
				<dc:publisher>Example Press</dc:publisher><dc:date>2025</dc:date>
				<dc:language>en</dc:language><dc:description>A short
				 description.</dc:description>
			</metadata>
			<manifest>
				<item id="foreign" href="Text/second.custom" media-type="application/x-test" fallback="second"/>
				<item id="second" href="Text/second.xhtml" media-type="application/xhtml+xml"/>
				<item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
				<item id="first" href="Text/first%20chapter.xhtml#start" media-type="application/xhtml+xml"/>
			</manifest>
			<spine><itemref idref="cover" linear="no"/><itemref idref="first"/><itemref idref="foreign"/></spine>
		</package>`},
		{"Book/Text/First Chapter.xhtml", `<html><body>Wrong chapter for the first spine item.</body></html>`},
		{"Book/Text/second.xhtml", `<html><body><p>Second section.</p></body></html>`},
		{"Book/Text/first chapter.xhtml", `<html><head><title>Hidden title</title></head><body>
			<h1>First Section</h1><p>Hello <em>lagom</em> &amp; friends.<br/>New line.</p>
			<p hidden="">Hidden text.</p><script>hidden()</script>
		</body></html>`},
	}
	for _, entry := range entries {
		writer, err := archive.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(entry.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	want := publication.Contents{
		Title: "A & B", Author: "Author Name",
		Metadata: publication.Metadata{Publisher: "Example Press", Date: "2025", Language: "en", Description: "A short description."},
		Sections: []publication.Section{
			{
				Text:     "First Section\n\nHello lagom & friends.\nNew line.",
				Headings: []publication.Heading{{Start: 0, End: len("First Section"), Level: 1}},
				Styles:   []publication.StyleSpan{{Start: len("First Section\n\nHello "), End: len("First Section\n\nHello lagom"), Open: "\x1b[3m"}},
			},
			{Text: "Second section."},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Open() = %#v, want %#v", got, want)
	}
}

func TestDocumentStylesUsesLinkedStylesheet(t *testing.T) {
	data := []byte(`<html><head><style>.quiet { font-style: italic }</style></head><body><p>Plain <span class="quiet">quiet</span> <b>bold</b>.</p></body></html>`)
	section, textNodes, err := documentSectionWithRanges(data)
	if err != nil {
		t.Fatal(err)
	}
	styles, err := documentStyles(data, textNodes, []string{`.quiet { text-decoration: underline }`})
	if err != nil {
		t.Fatal(err)
	}
	if len(styles) < 2 {
		t.Fatalf("documentStyles() = %#v, want italic and bold formatting", styles)
	}
	if got := section.Text[styles[0].Start:styles[0].End]; got != "quiet" {
		t.Errorf("first style covers %q, want quiet", got)
	}
	if !strings.Contains(styles[0].Open, "3") || !strings.Contains(styles[0].Open, "4") {
		t.Errorf("linked and inline styles were not combined: %q", styles[0].Open)
	}
	if !needsCSSFormatting(data, []string{`.quiet { text-decoration: underline }`}) {
		t.Fatal("CSS formatting on a span should use the renderer")
	}
	if needsCSSFormatting([]byte(`<p><em class="quiet">already italic</em></p>`), []string{`.quiet { font-style: italic }`}) {
		t.Fatal("semantic emphasis should not require a full CSS render")
	}
	if !needsCSSFormatting([]byte(`<p><span style="color: red">colored</span></p>`), nil) {
		t.Fatal("inline text styling should use the renderer without a linked stylesheet")
	}
}

func TestTrimmedBounds(t *testing.T) {
	for _, text := range []string{"", " \t\n ", "  chapter title\n"} {
		lo, hi := trimmedBounds(text)
		if lo < 0 || hi < lo || hi > len(text) {
			t.Errorf("trimmedBounds(%q) = (%d, %d), want a valid subrange", text, lo, hi)
		}
		if got := text[lo:hi]; got != strings.TrimSpace(text) {
			t.Errorf("trimmedBounds(%q) gives %q, want %q", text, got, strings.TrimSpace(text))
		}
	}
}

func TestDocumentSectionUnderlinesOnlyLinkedAnchors(t *testing.T) {
	section, err := documentSection([]byte(`<html><body><p><a id="start">plain anchor</a> <a href="#start">linked text</a></p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(section.Styles) != 1 {
		t.Fatalf("styles = %#v, want only the hyperlink span", section.Styles)
	}
	style := section.Styles[0]
	if got := section.Text[style.Start:style.End]; got != "linked text" || style.Open != "\x1b[4m" {
		t.Fatalf("anchor style = %q %q, want underlined linked text", got, style.Open)
	}
}
