// Package epub loads the main reading order and text of an EPUB.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/shytikov/lagom/internal/publication"
	"golang.org/x/net/html"
)

// packageDocument is the subset of OPF XML that Open needs: metadata,
// manifest, and spine. Other OPF elements are ignored by the decoder.
type packageDocument struct {
	XMLName     xml.Name         `xml:"package"`
	Titles      []string         `xml:"metadata>title"`
	Authors     []string         `xml:"metadata>creator"`
	Publisher   string           `xml:"metadata>publisher"`
	Date        string           `xml:"metadata>date"`
	Language    string           `xml:"metadata>language"`
	Description string           `xml:"metadata>description"`
	Items       []packageItem    `xml:"manifest>item"`
	Guide       []guideReference `xml:"guide>reference"`
	Spine       struct {
		TOC   string `xml:"toc,attr"`
		Items []struct {
			ID     string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

// packageItem is one manifest entry. Fallback names another manifest ID
// to try when this item cannot be rendered as text.
type packageItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
	Fallback   string `xml:"fallback,attr"`
}

// Limit the uncompressed size of each resource read and the combined
// size of spine resources passed to the text extractor.
const (
	maxResourceSize  = 32 << 20
	maxTotalTextSize = 128 << 20
)

// Open parses the EPUB reading order into the format-neutral book model.
func Open(filename string) (publication.Contents, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return publication.Contents{}, err
	}
	defer archive.Close()

	files, err := indexResources(archive.File)
	if err != nil {
		return publication.Contents{}, err
	}

	packagePath, pkg, err := files.openPackage()
	if err != nil {
		return publication.Contents{}, err
	}
	result := pkg.contents(filename)
	manifest := pkg.manifest()
	var sectionPaths map[string]int
	result.Sections, sectionPaths, err = pkg.readSections(files, packagePath, manifest)
	if err != nil {
		return publication.Contents{}, err
	}
	result.TOC = pkg.readTOC(files, packagePath, manifest, sectionPaths)
	result.StartSection = pkg.readingStart(files, packagePath, manifest, sectionPaths)
	return result, nil
}

// openPackage reads the first decodable package document named by the EPUB
// container. It returns an error when the container has no usable rootfile.
func (files resources) openPackage() (string, packageDocument, error) {
	var container struct {
		XMLName   xml.Name `xml:"container"`
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := files.decode("META-INF/container.xml", &container); err != nil {
		return "", packageDocument{}, err
	}
	if len(container.Rootfiles) == 0 {
		return "", packageDocument{}, errors.New("EPUB container has no package document")
	}

	var packagePath string
	var pkg packageDocument
	var packageErr error
	for _, rootfile := range container.Rootfiles {
		if rootfile.Path == "" {
			continue
		}
		var candidate packageDocument
		if err := files.decode(rootfile.Path, &candidate); err != nil {
			packageErr = err
			continue
		}
		packagePath, pkg = rootfile.Path, candidate
		break
	}
	if packagePath == "" {
		if packageErr != nil {
			return "", packageDocument{}, packageErr
		}
		return "", packageDocument{}, errors.New("EPUB container has no package document")
	}
	return packagePath, pkg, nil
}

// contents cleans package metadata and uses the filename when the package
// has no non-empty title.
func (pkg packageDocument) contents(filename string) publication.Contents {
	result := publication.Contents{Title: cleanLabel(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))}
	for _, title := range pkg.Titles {
		if title = cleanLabel(title); title != "" {
			result.Title = title
			break
		}
	}
	var authors []string
	for _, author := range pkg.Authors {
		if author = cleanLabel(author); author != "" {
			authors = append(authors, author)
		}
	}
	result.Author = strings.Join(authors, ", ")
	result.Metadata = publication.Metadata{
		Publisher: cleanLabel(pkg.Publisher), Date: cleanLabel(pkg.Date),
		Language: cleanLabel(pkg.Language), Description: cleanLabel(pkg.Description),
	}
	return result
}

// manifest indexes items by their package-document IDs.
func (pkg packageDocument) manifest() map[string]packageItem {
	manifest := make(map[string]packageItem, len(pkg.Items))
	for _, item := range pkg.Items {
		manifest[item.ID] = item
	}
	return manifest
}

// readSections extracts readable linear spine items in reading order,
// follows manifest fallbacks, and enforces the combined text size limit.
// It also maps resource paths to their section indexes for navigation.
func (pkg packageDocument) readSections(files resources, packagePath string, manifest map[string]packageItem) ([]publication.Section, map[string]int, error) {
	totalTextSize := 0
	sectionPaths := make(map[string]int)
	var sections []publication.Section
	for _, ref := range pkg.Spine.Items {
		if ref.Linear == "no" {
			continue
		}
		spineItem, ok := manifest[ref.ID]
		if !ok {
			return nil, nil, fmt.Errorf("spine references missing manifest item %q", ref.ID)
		}
		item, ok := spineItem.textResource(manifest)
		if !ok {
			return nil, nil, fmt.Errorf(
				"cannot read linear spine item %q (%s, %q): no supported text fallback",
				spineItem.ID, spineItem.MediaType, spineItem.Href,
			)
		}
		name, err := resourcePath(packagePath, item.Href)
		if err != nil {
			return nil, nil, err
		}
		source, err := files.read(name)
		if err != nil {
			return nil, nil, err
		}
		if len(source) > maxTotalTextSize-totalTextSize {
			return nil, nil, fmt.Errorf("EPUB text resources exceed %d MiB in total", maxTotalTextSize>>20)
		}
		totalTextSize += len(source)
		content, textRanges, err := documentSectionWithRanges(source)
		if err != nil {
			return nil, nil, fmt.Errorf("read %q: %w", name, err)
		}
		if content.Text != "" {
			stylesheets := readStylesheets(source, files, path.Dir(name))
			// HTML tags already cover ordinary emphasis. htmlterm does full layout,
			// so reserve it for CSS that adds styling the tags cannot express.
			if needsCSSFormatting(source, stylesheets) {
				content.Styles, err = documentStyles(source, textRanges, stylesheets)
				if err != nil {
					return nil, nil, fmt.Errorf("format %q: %w", name, err)
				}
			}
			// Navigation resolves a resource path to one section; keep its first
			// spine occurrence if a malformed or unusual book repeats the item.
			if _, exists := sectionPaths[name]; !exists {
				sectionPaths[name] = len(sections)
			}
			sections = append(sections, content)
		}
	}
	if len(sections) == 0 {
		return nil, nil, errors.New("EPUB has no readable text in its main reading order")
	}
	return sections, sectionPaths, nil
}

// readStylesheets loads local stylesheet links from one XHTML resource.
func readStylesheets(source []byte, files resources, directory string) []string {
	decoded, _ := xmlSource(source)
	document, err := html.Parse(decoded)
	if err != nil {
		return nil
	}
	var stylesheets []string
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "style" {
			var css strings.Builder
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.TextNode {
					css.WriteString(child.Data)
				}
			}
			if css.Len() > 0 {
				stylesheets = append(stylesheets, css.String())
			}
		}
		if node.Type == html.ElementNode && node.Data == "link" {
			var href string
			isStylesheet := false
			for _, attr := range node.Attr {
				switch attr.Key {
				case "href":
					href = attr.Val
				case "rel":
					for _, rel := range strings.Fields(strings.ToLower(attr.Val)) {
						isStylesheet = isStylesheet || rel == "stylesheet"
					}
				}
			}
			if isStylesheet && href != "" {
				if name, err := resourcePath(directory, href); err == nil {
					if css, err := files.read(name); err == nil {
						stylesheets = append(stylesheets, string(css))
					}
				}
				// A missing optional stylesheet must not make readable spine text fail.
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	return stylesheets
}

// textResource follows manifest fallback links until it finds an item with
// a media type the reader can extract text from, or no usable item.
func (item packageItem) textResource(manifest map[string]packageItem) (packageItem, bool) {
	seen := make(map[string]bool)
	for {
		switch item.MediaType {
		case "application/xhtml+xml", "text/html", "image/svg+xml":
			return item, true
		}
		// A malformed fallback cycle must not trap the spine reader.
		if item.Fallback == "" || seen[item.Fallback] {
			break
		}
		seen[item.Fallback] = true
		next, ok := manifest[item.Fallback]
		if !ok {
			break
		}
		item = next
	}
	return packageItem{}, false
}

// Manifest hrefs are archive-relative URLs. Rejecting schemes, absolute paths,
// and paths above the archive root keeps resource reads inside the EPUB.
func resourcePath(packagePath, href string) (string, error) {
	ref, err := url.Parse(href)
	if err != nil || ref.Scheme != "" || ref.Host != "" || ref.Path == "" || strings.HasPrefix(ref.Path, "/") {
		return "", fmt.Errorf("invalid EPUB resource reference %q", href)
	}
	name := path.Join(path.Dir(packagePath), ref.Path)
	if name == ".." || strings.HasPrefix(name, "../") {
		return "", fmt.Errorf("EPUB resource %q is outside the archive root", href)
	}
	return name, nil
}
