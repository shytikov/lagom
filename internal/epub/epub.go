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
	Title    string
	Author   string
	Sections []Section
}

// A Section holds the normalized text and formatting used by the reader.
type Section struct {
	Text     string
	Headings []Heading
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
	XMLName xml.Name      `xml:"package"`
	Titles  []string      `xml:"metadata>title"`
	Authors []string      `xml:"metadata>creator"`
	Items   []packageItem `xml:"manifest>item"`
	Spine   []struct {
		ID     string `xml:"idref,attr"`
		Linear string `xml:"linear,attr"`
	} `xml:"spine>itemref"`
}

// packageItem is one manifest entry. Fallback names another manifest ID
// to try when this item cannot be rendered as text.
type packageItem struct {
	ID        string `xml:"id,attr"`
	Href      string `xml:"href,attr"`
	MediaType string `xml:"media-type,attr"`
	Fallback  string `xml:"fallback,attr"`
}

// Resource and cumulative text caps protect against decompression bombs
// and runaway archives; Open rejects anything beyond them.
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

	files := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		name := strings.ToLower(file.Name)
		if _, exists := files[name]; exists {
			return Book{}, fmt.Errorf("EPUB contains duplicate archive entry %q", file.Name)
		}
		files[name] = file
	}

	var container struct {
		XMLName   xml.Name `xml:"container"`
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := decodeResource(files, "META-INF/container.xml", &container); err != nil {
		return Book{}, err
	}
	if len(container.Rootfiles) == 0 {
		return Book{}, errors.New("EPUB container has no package document")
	}

	var packagePath string
	var pkg packageDocument
	var packageErr error
	for _, rootfile := range container.Rootfiles {
		if rootfile.Path == "" {
			continue
		}
		var candidate packageDocument
		if err := decodeResource(files, rootfile.Path, &candidate); err != nil {
			packageErr = err
			continue
		}
		packagePath, pkg = rootfile.Path, candidate
		packageErr = nil
		break
	}
	if packagePath == "" {
		if packageErr != nil {
			return Book{}, packageErr
		}
		return Book{}, errors.New("EPUB container has no package document")
	}

	result := Book{Title: cleanLabel(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))}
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

	manifest := make(map[string]packageItem, len(pkg.Items))
	for _, item := range pkg.Items {
		manifest[item.ID] = item
	}

	totalTextSize := 0
	for _, ref := range pkg.Spine {
		if ref.Linear == "no" {
			continue
		}
		item, ok := manifest[ref.ID]
		if !ok {
			return Book{}, fmt.Errorf("spine references missing manifest item %q", ref.ID)
		}
		item, ok = textResource(item, manifest)
		if !ok {
			continue
		}
		name, err := resourcePath(packagePath, item.Href)
		if err != nil {
			return Book{}, err
		}
		source, err := readResource(files, name)
		if err != nil {
			return Book{}, err
		}
		if len(source) > maxTotalTextSize-totalTextSize {
			return Book{}, fmt.Errorf("EPUB text resources exceed %d MiB in total", maxTotalTextSize>>20)
		}
		totalTextSize += len(source)
		content, err := documentSection(source)
		if err != nil {
			return Book{}, fmt.Errorf("read %q: %w", name, err)
		}
		if content.Text != "" {
			result.Sections = append(result.Sections, content)
		}
	}
	if len(result.Sections) == 0 {
		return Book{}, errors.New("EPUB has no readable text in its main reading order")
	}
	return result, nil
}

// textResource follows manifest fallback links until it finds an item with
// a media type the reader can extract text from, or no usable item.
func textResource(item packageItem, manifest map[string]packageItem) (packageItem, bool) {
	// Each fallback points to a manifest ID. Bound the walk in case IDs form a cycle.
	for range len(manifest) {
		switch item.MediaType {
		case "application/xhtml+xml", "text/html", "image/svg+xml":
			return item, true
		}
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
