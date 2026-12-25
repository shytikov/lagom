package main

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/shytikov/lagom/internal/epub"
)

// openBook loads an EPUB file or reads bounded input from stdin when source is "-".
// Piped input is normalized to one section: CRLF and lone CR become LF,
// tabs become spaces, and other control characters are dropped. Metadata
// and heading formatting are unavailable in this mode.
func openBook(source string, stdin io.Reader) (epub.Book, error) {
	if source != "-" {
		return epub.Open(source)
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxStandardInputSize+1))
	if err != nil {
		return epub.Book{}, fmt.Errorf("read standard input: %w", err)
	}
	if len(data) > maxStandardInputSize {
		return epub.Book{}, fmt.Errorf("standard input exceeds %d MiB", maxStandardInputSize>>20)
	}
	input := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(data))
	text := strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, input)
	text = strings.TrimSpace(text)
	if text == "" {
		return epub.Book{}, fmt.Errorf("standard input has no readable text")
	}
	return epub.Book{
		Title:    "Standard input",
		Sections: []epub.Section{{Text: text}},
	}, nil
}
