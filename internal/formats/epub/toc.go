package epub

import (
	"strings"

	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html"
)

// readTOC prefers the EPUB 3 navigation document and falls back to EPUB 2 NCX.
func (pkg packageDocument) readTOC(files resources, packagePath string, manifest map[string]packageItem, sections map[string]int) []publication.NavigationEntry {
	for _, item := range pkg.Items {
		if !containsToken(item.Properties, "nav") {
			continue
		}
		name, err := resourcePath(packagePath, item.Href)
		if err != nil {
			continue
		}
		if entries := readNavigationDocument(files, name, sections); len(entries) > 0 {
			return entries
		}
	}

	item, ok := manifest[pkg.Spine.TOC]
	if !ok {
		return nil
	}
	ncxPath, err := resourcePath(packagePath, item.Href)
	if err != nil {
		return nil
	}
	return readNCX(files, ncxPath, sections)
}

func readNavigationDocument(files resources, name string, sections map[string]int) []publication.NavigationEntry {
	data, err := files.read(name)
	if err != nil {
		return nil
	}
	source, _ := xmlSource(data)
	doc, err := html.Parse(source)
	if err != nil {
		return nil
	}
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "nav" || !containsToken(navAttr(node, "epub:type"), "toc") {
			continue
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == "ol" {
				return readNavList(child, name, sections)
			}
		}
	}
	return nil
}

func readNavList(list *html.Node, base string, sections map[string]int) []publication.NavigationEntry {
	var entries []publication.NavigationEntry
	for child := list.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || child.Data != "li" {
			continue
		}
		entry := publication.NavigationEntry{Section: -1}
		var nested *html.Node
		for item := child.FirstChild; item != nil; item = item.NextSibling {
			if item.Type != html.ElementNode {
				continue
			}
			switch item.Data {
			case "a", "span":
				if entry.Title == "" {
					entry.Title = cleanLabel(navText(item))
				}
				if item.Data == "a" {
					entry.Section = sectionForHref(base, navAttr(item, "href"), sections)
				}
			case "ol":
				nested = item
			}
		}
		if nested != nil {
			entry.Children = readNavList(nested, base, sections)
		}
		if entry.Title != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

// navText returns an item's own label while excluding nested navigation lists.
func navText(node *html.Node) string {
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(current *html.Node) {
		if current.Type == html.ElementNode && (current.Data == "ol" || current.Data == "ul") {
			return
		}
		if current.Type == html.TextNode {
			text.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return text.String()
}

type ncxDocument struct {
	NavMap struct {
		Points []ncxPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxPoint struct {
	Label struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Source string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxPoint `xml:"navPoint"`
}

func readNCX(files resources, name string, sections map[string]int) []publication.NavigationEntry {
	var document ncxDocument
	if err := files.decode(name, &document); err != nil {
		return nil
	}
	return convertNCXPoints(document.NavMap.Points, name, sections)
}

func convertNCXPoints(points []ncxPoint, base string, sections map[string]int) []publication.NavigationEntry {
	var entries []publication.NavigationEntry
	for _, point := range points {
		entry := publication.NavigationEntry{
			Title: cleanLabel(point.Label.Text), Section: sectionForHref(base, point.Content.Source, sections),
			Children: convertNCXPoints(point.Children, base, sections),
		}
		if entry.Title != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

func sectionForHref(base, href string, sections map[string]int) int {
	if href == "" {
		return -1
	}
	name, _, ok := navigationTarget(base, href)
	if !ok {
		return -1
	}
	if section, ok := sections[name]; ok {
		return section
	}
	return -1
}
