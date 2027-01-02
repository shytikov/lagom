// Package fb2 loads FictionBook 2 publications into the shared reader model.
package fb2

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html/charset"
)

const maxBookSize = 128 << 20

type element struct {
	name     string
	attrs    []xml.Attr
	parts    []part
	children []*element
}

type part struct {
	text  string
	child *element
}

func (node *element) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	node.name = start.Name.Local
	node.attrs = start.Attr
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if token.Name.Local == "binary" {
				if err := decoder.Skip(); err != nil {
					return err
				}
				continue
			}
			child := new(element)
			if err := decoder.DecodeElement(child, &token); err != nil {
				return err
			}
			node.children = append(node.children, child)
			node.parts = append(node.parts, part{child: child})
		case xml.CharData:
			node.parts = append(node.parts, part{text: string(token)})
		case xml.EndElement:
			return nil
		}
	}
}

// Open reads one FictionBook XML document and returns its readable body,
// metadata, and a table of contents derived from nested sections.
func Open(filename string) (publication.Contents, error) {
	file, err := os.Open(filename)
	if err != nil {
		return publication.Contents{}, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return publication.Contents{}, err
	}
	if info.Size() > maxBookSize {
		return publication.Contents{}, fmt.Errorf("FB2 file exceeds %d MiB", maxBookSize>>20)
	}

	decoder := xml.NewDecoder(io.LimitReader(file, maxBookSize+1))
	decoder.CharsetReader = charset.NewReaderLabel
	var root element
	if err := decoder.Decode(&root); err != nil {
		return publication.Contents{}, fmt.Errorf("parse FB2: %w", err)
	}
	if !strings.EqualFold(root.name, "FictionBook") {
		return publication.Contents{}, errors.New("not a FictionBook document")
	}

	book := readMetadata(&root)
	body := mainBody(&root)
	if body == nil {
		return publication.Contents{}, errors.New("FB2 has no readable body")
	}

	var contents textBuilder
	for _, child := range body.children {
		if child.name != "section" {
			contents.walk(child)
			continue
		}
		section := contents.section()
		if section.Text != "" {
			book.Sections = append(book.Sections, section)
		}
		contents = textBuilder{}
		entry, _ := readSection(child, &book.Sections)
		if entry.Title != "" {
			book.TOC = append(book.TOC, entry)
		} else {
			book.TOC = append(book.TOC, entry.Children...)
		}
	}
	if section := contents.section(); section.Text != "" {
		book.Sections = append(book.Sections, section)
	}
	if len(book.Sections) == 0 {
		return publication.Contents{}, errors.New("FB2 has no readable text")
	}
	return book, nil
}

func readMetadata(root *element) publication.Contents {
	book := publication.Contents{}
	description := root.child("description")
	if titleInfo := description.child("title-info"); titleInfo != nil {
		book.Title = clean(titleInfo.childText("book-title"))
		book.Metadata.Language = clean(titleInfo.childText("lang"))
		if annotation := titleInfo.child("annotation"); annotation != nil {
			book.Metadata.Description = annotation.plainText()
		}

		var authors []string
		for _, author := range titleInfo.childrenNamed("author") {
			name := clean(strings.Join([]string{
				author.childText("first-name"), author.childText("middle-name"), author.childText("last-name"),
			}, " "))
			if name == "" {
				name = clean(author.childText("nickname"))
			}
			if name != "" {
				authors = append(authors, name)
			}
		}
		book.Author = strings.Join(authors, ", ")
	}
	if publishInfo := description.child("publish-info"); publishInfo != nil {
		book.Metadata.Publisher = clean(publishInfo.childText("publisher"))
		book.Metadata.Date = clean(publishInfo.childText("year"))
	}
	return book
}

func mainBody(root *element) *element {
	var first *element
	for _, body := range root.childrenNamed("body") {
		if body.attr("name") == "notes" {
			continue
		}
		if first == nil {
			first = body
		}
		if name := body.attr("name"); name == "" || name == "main" {
			return body
		}
	}
	return first
}

func readSection(node *element, sections *[]publication.Section) (publication.NavigationEntry, int) {
	title := ""
	for _, child := range node.children {
		if child.name == "title" {
			title = child.plainText()
			break
		}
	}

	var body textBuilder
	target := -1
	entry := publication.NavigationEntry{Title: title, Section: target}
	for _, child := range node.children {
		if child.name != "section" {
			body.walk(child)
			continue
		}
		if section := body.section(); section.Text != "" {
			if target < 0 {
				target = len(*sections)
				entry.Section = target
			}
			*sections = append(*sections, section)
		}
		body = textBuilder{}
		nested, nestedTarget := readSection(child, sections)
		if nested.Title != "" {
			entry.Children = append(entry.Children, nested)
		} else {
			entry.Children = append(entry.Children, nested.Children...)
		}
		if target < 0 && nestedTarget >= 0 {
			target = nestedTarget
			entry.Section = target
		}
	}
	if section := body.section(); section.Text != "" {
		if target < 0 {
			target = len(*sections)
			entry.Section = target
		}
		*sections = append(*sections, section)
	}
	return entry, target
}

type textBuilder struct {
	text     strings.Builder
	space    bool
	breaks   int
	headings []publication.Heading
	styles   []publication.StyleSpan
}

func (builder *textBuilder) walk(node *element) {
	if node == nil {
		return
	}
	if node.name == "image" || node.name == "binary" {
		return
	}
	if node.name == "empty-line" {
		builder.lineBreak(2)
		return
	}
	if node.name == "title" || node.name == "subtitle" || node.name == "p" ||
		node.name == "epigraph" || node.name == "cite" || node.name == "poem" || node.name == "stanza" {
		builder.lineBreak(2)
	}
	if node.name == "v" || node.name == "text-author" || node.name == "date" {
		builder.lineBreak(1)
	}

	start := builder.text.Len()
	for _, item := range node.parts {
		if item.child != nil {
			builder.walk(item.child)
		} else {
			builder.write(item.text)
		}
	}
	end := builder.text.Len()

	if node.name == "title" || node.name == "subtitle" {
		lo, hi := trimmedBounds(builder.text.String()[start:end])
		if lo < hi {
			level := 1
			if node.name == "subtitle" {
				level = 2
			}
			builder.headings = append(builder.headings, publication.Heading{Start: start + lo, End: start + hi, Level: level})
		}
	}
	if style := elementStyle(node.name); style != "" && end > start {
		builder.styles = append(builder.styles, publication.StyleSpan{Start: start, End: end, Open: style})
	}
	if node.name == "title" || node.name == "subtitle" || node.name == "p" ||
		node.name == "epigraph" || node.name == "cite" || node.name == "poem" || node.name == "stanza" {
		builder.lineBreak(2)
	}
	if node.name == "v" || node.name == "text-author" || node.name == "date" {
		builder.lineBreak(1)
	}
}

func (builder *textBuilder) write(value string) {
	for _, r := range value {
		if unicode.IsSpace(r) {
			builder.space = true
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if builder.text.Len() > 0 {
			switch {
			case builder.breaks > 0:
				for range builder.breaks {
					builder.text.WriteByte('\n')
				}
			case builder.space:
				builder.text.WriteByte(' ')
			}
		}
		builder.breaks = 0
		builder.space = false
		builder.text.WriteRune(r)
	}
}

func (builder *textBuilder) lineBreak(count int) {
	builder.breaks = max(builder.breaks, count)
	builder.space = false
}

func (builder *textBuilder) section() publication.Section {
	text := builder.text.String()
	lo, hi := trimmedBounds(text)
	for i := range builder.headings {
		builder.headings[i].Start -= lo
		builder.headings[i].End -= lo
	}
	for i := range builder.styles {
		builder.styles[i].Start -= lo
		builder.styles[i].End -= lo
	}
	return publication.Section{Text: text[lo:hi], Headings: builder.headings, Styles: builder.styles}
}

func elementStyle(name string) string {
	switch name {
	case "emphasis":
		return "\x1b[3m"
	case "strong":
		return "\x1b[1m"
	default:
		return ""
	}
}

func (node *element) plainText() string {
	var builder textBuilder
	builder.walk(node)
	return clean(builder.text.String())
}

func (node *element) child(name string) *element {
	for _, child := range node.children {
		if child.name == name {
			return child
		}
	}
	return nil
}

func (node *element) childrenNamed(name string) []*element {
	var children []*element
	for _, child := range node.children {
		if child.name == name {
			children = append(children, child)
		}
	}
	return children
}

func (node *element) childText(name string) string {
	if child := node.child(name); child != nil {
		return child.plainText()
	}
	return ""
}

func (node *element) attr(name string) string {
	for _, attr := range node.attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func clean(value string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)), " ")
}

func trimmedBounds(value string) (int, int) {
	start := len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
	return start, max(start, len(strings.TrimRightFunc(value, unicode.IsSpace)))
}
