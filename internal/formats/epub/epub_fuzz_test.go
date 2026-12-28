package epub

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func FuzzOpen(f *testing.F) {
	f.Add([]byte("not an EPUB"))
	f.Add(fuzzEPUB(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64<<20 {
			t.Skip()
		}
		filename := filepath.Join(t.TempDir(), "fuzz.epub")
		if err := os.WriteFile(filename, data, 0600); err != nil {
			t.Fatal(err)
		}
		_, _ = Open(filename)
	})
}

func FuzzDocumentSection(f *testing.F) {
	f.Add([]byte(`<html><body><h1>Title</h1><p>Text</p></body></html>`))
	f.Add([]byte{0xff, 0xfe, '<', 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = documentSection(data)
	})
}

func fuzzEPUB(t testing.TB) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	entries := map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package><manifest><item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="chapter"/></spine></package>`,
		"chapter.xhtml":          `<html><body><p>Seed text.</p></body></html>`,
	}
	for name, content := range entries {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
