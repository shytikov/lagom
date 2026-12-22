package reader

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/shytikov/lagom/internal/epub"
)

func TestViewGoldens(t *testing.T) {
	for _, size := range []struct{ width, height int }{{80, 20}, {40, 12}, {28, 10}} {
		name := "view_" + strconv.Itoa(size.width) + "x" + strconv.Itoa(size.height) + ".golden"
		t.Run(name, func(t *testing.T) {
			book := epub.Book{
				Title: "A Sample Book", Author: "Ada Reader",
				Sections: []epub.Section{{Text: "The first paragraph has enough words to wrap across narrow terminals.\n\nA second paragraph keeps the transcript layout visible."}},
			}
			model := New(book, DefaultTokenRunes, DefaultSpeed)
			if cmd := model.resize(size.width, size.height); cmd == nil {
				t.Fatal("initial resize should start the first stream")
			}
			model.finishStream()
			model.layoutHistory()
			got := ansi.Strip(model.View()) + "\n"
			path := filepath.Join("testdata", name)
			if os.Getenv("UPDATE_GOLDEN") != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("View() mismatch; run UPDATE_GOLDEN=1 go test ./internal/reader -run TestViewGoldens to update\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}
