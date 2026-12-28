package reader

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestViewGoldens(t *testing.T) {
	for _, size := range []struct{ width, height int }{{80, 20}, {40, 12}, {28, 10}} {
		name := "view_" + strconv.Itoa(size.width) + "x" + strconv.Itoa(size.height) + ".golden"
		t.Run(name, func(t *testing.T) {
			book := publication.Contents{
				Title: "A Sample Book", Author: "Ada Reader",
				Sections: []publication.Section{{Text: "The first paragraph has enough words to wrap across narrow terminals.\n\nA second paragraph keeps the transcript layout visible."}},
			}
			model := New(book, sessions.State{}, DefaultSpeed)
			if cmd := model.resize(size.width, size.height); cmd == nil {
				t.Fatal("initial resize should start the first stream")
			}
			model.finishStream()
			model.layoutHistory()
			got := normalizeGolden(ansi.Strip(model.View().Content))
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

func normalizeGolden(view string) string {
	lines := strings.Split(view, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n") + "\n"
}
