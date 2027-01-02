// Package books selects a format-specific loader and returns the shared publication model.
package books

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/shytikov/lagom/internal/formats/epub"
	"github.com/shytikov/lagom/internal/formats/fb2"
	"github.com/shytikov/lagom/internal/publication"
)

// Open loads a supported book format based on the file extension.
func Open(path string) (publication.Contents, error) {
	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".epub":
		return epub.Open(path)
	case ".fb2":
		return fb2.Open(path)
	default:
		return publication.Contents{}, fmt.Errorf("unsupported book format %q", extension)
	}
}
