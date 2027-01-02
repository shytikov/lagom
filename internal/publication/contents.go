// Package publication defines the format-neutral model shared by the reader
// and format-specific loaders.
package publication

// Contents contains publication metadata and readable sections in reading order.
type Contents struct {
	Title        string
	Author       string
	Metadata     Metadata
	Sections     []Section
	TOC          []NavigationEntry
	StartSection int // Initial section for a fresh reading session.
}

// NavigationEntry is one authored table-of-contents item. Section is the
// readable section containing its target, or -1 when the target is unavailable.
type NavigationEntry struct {
	Title    string
	Section  int
	Children []NavigationEntry
}

// Metadata holds optional publication details shared by supported formats.
type Metadata struct {
	Publisher   string
	Date        string
	Language    string
	Description string
}

// Section holds normalized text and heading positions for reader layout.
type Section struct {
	Text     string
	Headings []Heading   // Listed in document order.
	Styles   []StyleSpan // Inline formatting spans in document order.
	Quotes   []QuoteSpan // Block quote ranges in document order.
}

// Heading spans use half-open UTF-8 byte offsets into the section text.
type Heading struct {
	Start int
	End   int
	Level int
}

// QuoteSpan covers one block quote using half-open UTF-8 byte offsets.
type QuoteSpan struct {
	Start int
	End   int
}

// Label returns a concise display label from the publication title and author.
func (contents Contents) Label() string {
	switch {
	case contents.Title == "" && contents.Author == "":
		return "Untitled book"
	case contents.Title == "":
		return contents.Author
	case contents.Author == "":
		return contents.Title
	default:
		return contents.Title + " • " + contents.Author
	}
}
