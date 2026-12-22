package reader

import (
	"testing"

	"github.com/shytikov/lagom/internal/epub"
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
		_ = paginate([]epub.Section{{Text: text}}, width, height)
	})
}
