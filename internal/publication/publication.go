// Package publication defines the format-neutral model shared by the reader
// and format-specific loaders.
package publication

// Contents contains publication metadata and readable sections in reading order.
type Contents struct {
	Title        string
	Author       string
	Metadata     Metadata
	Sections     []Section
	StartSection int // Initial section for a fresh reading session.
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
	Headings []Heading // Listed in document order.
}

// Heading spans use half-open UTF-8 byte offsets into the section text.
type Heading struct {
	Start int
	End   int
	Level int
}
