package publication

import "strings"

// StyleKind is a bit set of semantic inline styles.
type StyleKind uint8

const None StyleKind = 0

const (
	Bold StyleKind = 1 << iota
	Italic
	Underline
	Strikethrough
)

// StyleSpan applies one or more semantic styles to a half-open UTF-8 byte range.
type StyleSpan struct {
	Start int
	End   int
	Kind  StyleKind
}

// StyleForElement maps common markup names to the semantic style they express.
func StyleForElement(name string) StyleKind {
	switch strings.ToLower(name) {
	case "strong", "b":
		return Bold
	case "emphasis", "em", "i":
		return Italic
	case "u":
		return Underline
	case "s", "strike", "del":
		return Strikethrough
	default:
		return None
	}
}
