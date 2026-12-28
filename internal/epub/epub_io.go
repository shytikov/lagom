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

// resources resolves exact ZIP names first and accepts a unique
// case-insensitive match for books with inconsistent references.
type resources struct {
	exact  map[string]*zip.File
	folded map[string]*zip.File
}

// indexResources rejects duplicate archive names and records unambiguous
// case-insensitive matches for resource references with incorrect casing.
func indexResources(files []*zip.File) (resources, error) {
	index := resources{
		exact:  make(map[string]*zip.File, len(files)),
		folded: make(map[string]*zip.File, len(files)),
	}
	for _, file := range files {
		if _, exists := index.exact[file.Name]; exists {
			return resources{}, fmt.Errorf("EPUB contains duplicate archive entry %q", file.Name)
		}
		index.exact[file.Name] = file
		name := strings.ToLower(file.Name)
		if _, exists := index.folded[name]; exists {
			index.folded[name] = nil
		} else {
			index.folded[name] = file
		}
	}
	return index, nil
}

// read opens an exact archive-name match first, then a unique
// case-insensitive match, and enforces the per-resource size limit.
func (files resources) read(name string) ([]byte, error) {
	file := files.exact[name]
	if file == nil {
		match, exists := files.folded[strings.ToLower(name)]
		if !exists {
			return nil, fmt.Errorf("EPUB resource %q is missing", name)
		}
		if match == nil {
			return nil, fmt.Errorf("EPUB resource %q has ambiguous capitalization", name)
		}
		file = match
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

// xmlSource strips a UTF-8 BOM or transcodes UTF-16 input with a BOM.
// The second result tells decode to leave already transcoded input alone.
func xmlSource(data []byte) (io.Reader, bool) {
	// The BOM specifies the byte order for UTF-16 input.
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		encoding := textunicode.UTF16(textunicode.BigEndian, textunicode.ExpectBOM)
		return encoding.NewDecoder().Reader(bytes.NewReader(data)), true
	}
	return bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), false
}

// decode reads and XML-decodes one archive entry into value.
// The XML declaration charset is honored via CharsetReader, except for
// the UTF-16 case handled by xmlSource.
func (files resources) decode(name string, value any) error {
	data, err := files.read(name)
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
