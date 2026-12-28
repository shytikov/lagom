package reader

import (
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/publication"
)

func FuzzPaginate(f *testing.F) {
	f.Add("A paragraph with words.\n\nAnother paragraph.", 80, 16)
	f.Add("世界 👩‍💻\n\n", 1, 1)
	f.Fuzz(func(t *testing.T, text string, width, height int) {
		if len(text) > 1<<20 {
			t.Skip()
		}
		width = int(uint(width)%160) + 1
		height = int(uint(height)%60) + 1
		end := 0
		for _, page := range paginate([]publication.Section{{Text: text}}, width, height) {
			if len(page.lines) == 0 || len(page.lines) > height {
				t.Fatalf("page has %d lines for height %d", len(page.lines), height)
			}
			for _, line := range page.lines {
				if line.start < end || line.end < line.start || line.end > len(text) {
					t.Fatalf("invalid line %+v after offset %d", line, end)
				}
				if gap := text[end:line.start]; strings.TrimSpace(gap) != "" {
					t.Fatalf("pagination omitted %q", gap)
				}
				end = line.end
			}
		}
		if gap := text[end:]; strings.TrimSpace(gap) != "" {
			t.Fatalf("pagination omitted trailing text %q", gap)
		}
	})
}
