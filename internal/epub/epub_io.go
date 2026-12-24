package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"unicode"

	"golang.org/x/net/html/charset"
	textunicode "golang.org/x/text/encoding/unicode"
)

// readResource reads one archive entry by case-insensitive name, capped at
// maxResourceSize. Archive keys are lowercased in Open; lookups must match.
func readResource(files map[string]*zip.File, name string) ([]byte, error) {
	file := files[strings.ToLower(name)]
	if file == nil {
		return nil, fmt.Errorf("EPUB resource %q is missing", name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", name, err)
	}
	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, maxResourceSize+1))
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", name, err)
	}
	if len(data) > maxResourceSize {
		return nil, fmt.Errorf("EPUB resource %q exceeds %d MiB", name, maxResourceSize>>20)
	}
	return data, nil
}

// xmlSource returns a reader over data decoded to UTF-8 for the XML and
// HTML parsers. The second result reports UTF-16 input so decodeResource
// can keep a stale UTF-16 encoding declaration from being re-decoded.
func xmlSource(data []byte) (io.Reader, bool) {
	// Decode a UTF-16 BOM before handing markup to the parsers.
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		encoding := textunicode.UTF16(textunicode.BigEndian, textunicode.ExpectBOM)
		return encoding.NewDecoder().Reader(bytes.NewReader(data)), true
	}
	return bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), false
}

// decodeResource reads and XML-decodes one archive entry into value.
// The XML declaration charset is honored via CharsetReader, except for
// the UTF-16 case handled by xmlSource.
func decodeResource(files map[string]*zip.File, name string, value any) error {
	data, err := readResource(files, name)
	if err != nil {
		return err
	}
	source, wasUTF16 := xmlSource(data)
	decoder := xml.NewDecoder(source)
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		// The XML declaration can still say UTF-16 after xmlSource transcodes it.
		if wasUTF16 && strings.HasPrefix(strings.ToLower(label), "utf-16") {
			return input, nil
		}
		return charset.NewReaderLabel(label, input)
	}
	if err := decoder.Decode(value); err != nil {
		return fmt.Errorf("parse %q: %w", name, err)
	}
	return nil
}

// cleanLabel collapses whitespace and strips control characters from
// metadata labels such as titles and author names.
func cleanLabel(value string) string {
	return strings.Join(strings.Fields(strings.Map(withoutControl, value)), " ")
}

// withoutControl drops control characters but keeps whitespace, so
// cleanLabel can collapse the survivors with strings.Fields.
func withoutControl(r rune) rune {
	if unicode.IsControl(r) && !unicode.IsSpace(r) {
		return -1
	}
	return r
}
