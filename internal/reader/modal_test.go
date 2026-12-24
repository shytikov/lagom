package reader

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestOverlayPreservesColumnsAroundWideGraphemes(t *testing.T) {
	for _, test := range []struct {
		name, row, want string
		x               int
	}{
		{"left edge", "a界bcde", "a [ ]de", 2},
		{"right edge", "abc界tail", "a[ ] tail", 1},
		{"both edges", "a界b👩‍💻tail", "a [ ] tail", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := []string{"\x1b[2m" + test.row + "\x1b[0m"}
			got := overlayBox(rows, []string{"[ ]"}, rect{x: test.x, width: 3, height: 1})
			if text := ansi.Strip(got[0]); text != test.want {
				t.Fatalf("overlay = %q, want %q", text, test.want)
			}
		})
	}
}
