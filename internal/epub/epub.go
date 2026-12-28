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
)

// Book contains the publication metadata and sections in reading order.
type Book struct {
	Title        string
	Author       string
	Metadata     Metadata
	Sections     []Section
	StartSection int // Initial section for a fresh reading session.
}

// Metadata holds optional details from the EPUB package document.
type Metadata struct {
	Publisher, Date, Language, Description string
}

// A Section holds the normalized text and formatting used by the reader.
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

// Open loads the linear reading order declared by the EPUB package.
func Open(filename string) (Book, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return Book{}, err
	}
	defer archive.Close()

	files, err := indexResources(archive.File)
	if err != nil {
		return Book{}, err
	}

	packagePath, pkg, err := openPackage(files)
	if err != nil {
		return Book{}, err
	}
	book := bookMetadata(filename, pkg)
	manifest := manifestByID(pkg.Items)
	var sectionPaths map[string]int
	book.Sections, sectionPaths, err = readSections(files, packagePath, pkg, manifest)
	if err != nil {
		return Book{}, err
	}
	book.StartSection = readingStart(files, packagePath, pkg, manifest, sectionPaths)
	return book, nil
}

// openPackage reads the first decodable package document named by the EPUB
// container. It returns an error when the container has no usable rootfile.
func openPackage(files resources) (string, packageDocument, error) {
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

// bookMetadata cleans package metadata and uses the filename as the title
// when the package has no non-empty title.
func bookMetadata(filename string, pkg packageDocument) Book {
	book := Book{Title: cleanLabel(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))}
	for _, title := range pkg.Titles {
		if title = cleanLabel(title); title != "" {
			book.Title = title
			break
		}
	}
	var authors []string
	for _, author := range pkg.Authors {
		if author = cleanLabel(author); author != "" {
			authors = append(authors, author)
		}
	}
	book.Author = strings.Join(authors, ", ")
	book.Metadata = Metadata{
		Publisher: cleanLabel(pkg.Publisher), Date: cleanLabel(pkg.Date),
		Language: cleanLabel(pkg.Language), Description: cleanLabel(pkg.Description),
	}
	return book
}

// manifestByID indexes manifest items by their package-document IDs.
func manifestByID(items []packageItem) map[string]packageItem {
	manifest := make(map[string]packageItem, len(items))
	for _, item := range items {
		manifest[item.ID] = item
	}
	return manifest
}

// readSections extracts readable linear spine items in reading order,
// follows manifest fallbacks, and enforces the combined text size limit.
// It also maps resource paths to their section indexes for navigation.
func readSections(files resources, packagePath string, pkg packageDocument, manifest map[string]packageItem) ([]Section, map[string]int, error) {
	totalTextSize := 0
	sectionPaths := make(map[string]int)
	var sections []Section
	for _, ref := range pkg.Spine.Items {
		if ref.Linear == "no" {
			continue
		}
		item, ok := manifest[ref.ID]
		if !ok {
			return nil, nil, fmt.Errorf("spine references missing manifest item %q", ref.ID)
		}
		item, ok = textResource(item, manifest)
		if !ok {
			continue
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
		content, err := documentSection(source)
		if err != nil {
			return nil, nil, fmt.Errorf("read %q: %w", name, err)
		}
		if content.Text != "" {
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

// textResource follows manifest fallback links until it finds an item with
// a media type the reader can extract text from, or no usable item.
func textResource(item packageItem, manifest map[string]packageItem) (packageItem, bool) {
	seen := make(map[string]bool)
	for {
		switch item.MediaType {
		case "application/xhtml+xml", "text/html", "image/svg+xml":
			return item, true
		}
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

// Manifest hrefs are URLs relative to the package document inside the archive.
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
