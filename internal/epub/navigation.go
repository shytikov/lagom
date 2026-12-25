package epub

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type guideReference struct {
	Type string `xml:"type,attr"`
	Href string `xml:"href,attr"`
}

// readingStart uses explicit body landmarks first. An EPUB 2 contents
// marker can also identify front matter when the NCX lists the next section.
func readingStart(files resources, packagePath string, pkg packageDocument, manifest map[string]packageItem, sections map[string]int) int {
	for _, item := range pkg.Items {
		if containsToken(item.Properties, "nav") {
			name, err := resourcePath(packagePath, item.Href)
			if err == nil {
				if href := bodyLandmark(files, name); href != "" {
					if section, ok := startSection(name, href, sections); ok {
						return section
					}
				}
			}
		}
	}
	for _, ref := range pkg.Guide {
		if ref.Type == "text" {
			if section, ok := startSection(packagePath, ref.Href, sections); ok {
				return section
			}
		}
	}
	item, ok := manifest[pkg.Spine.TOC]
	if !ok {
		return 0
	}
	ncxPath, err := resourcePath(packagePath, item.Href)
	if err != nil {
		return 0
	}
	for _, ref := range pkg.Guide {
		if ref.Type == "toc" {
			if section := sectionAfterContents(files, packagePath, ncxPath, ref.Href, sections); section > 0 {
				return section
			}
		}
	}
	return 0
}

// startSection accepts whole-document landmarks. A fragment can point past
// readable text in a shared file, so leave those positions alone.
func startSection(base, href string, sections map[string]int) (int, bool) {
	name, fragment, ok := navigationTarget(base, href)
	if !ok || fragment != "" {
		return 0, false
	}
	section, ok := sections[name]
	return section, ok
}

func navigationTarget(base, href string) (name, fragment string, ok bool) {
	name, err := resourcePath(base, href)
	if err != nil {
		return "", "", false
	}
	ref, _ := url.Parse(href)
	return name, ref.Fragment, true
}

func containsToken(value, token string) bool {
	for field := range strings.FieldsSeq(value) {
		if field == token {
			return true
		}
	}
	return false
}

func bodyLandmark(files resources, name string) string {
	data, err := files.read(name)
	if err != nil {
		return ""
	}
	source, _ := xmlSource(data)
	doc, err := html.Parse(source)
	if err != nil {
		return ""
	}
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "nav" || !containsToken(navAttr(node, "epub:type"), "landmarks") {
			continue
		}
		for link := range node.Descendants() {
			if link.Type == html.ElementNode && link.Data == "a" && containsToken(navAttr(link, "epub:type"), "bodymatter") {
				return navAttr(link, "href")
			}
		}
	}
	return ""
}

func navAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func sectionAfterContents(files resources, packagePath, ncxPath, href string, sections map[string]int) int {
	tocPath, tocFragment, ok := navigationTarget(packagePath, href)
	if !ok {
		return 0
	}
	tocSection, ok := sections[tocPath]
	if !ok {
		return 0
	}
	// Only start in the immediately following readable section. This keeps
	// unlisted introductions and other intervening spine content visible.
	var ncx struct {
		Points []struct {
			Content struct {
				Href string `xml:"src,attr"`
			} `xml:"content"`
		} `xml:"navMap>navPoint"`
	}
	if err := files.decode(ncxPath, &ncx); err != nil {
		return 0
	}
	found := false
	for _, point := range ncx.Points {
		name, fragment, ok := navigationTarget(ncxPath, point.Content.Href)
		if !ok {
			continue
		}
		if found {
			if section, ok := sections[name]; ok && section == tocSection+1 {
				return section
			}
			return 0
		}
		found = name == tocPath && fragment == tocFragment
	}
	return 0
}
