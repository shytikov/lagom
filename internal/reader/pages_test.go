package reader

import (
	"slices"
	"strings"
	"testing"
)

func TestPagesKeepCompleteParagraphs(t *testing.T) {
	first := "First line.\nSecond line."
	second := "Third line.\nFourth line."
	third := "Fifth line."
	text := strings.Join([]string{first, second, third}, "\n\n")
	pages := paginate(plainSections(text), 16, 4)
	got := pagePassages(text, pages)
	if want := []string{first, second + "\n\n" + third}; !slices.Equal(got, want) {
		t.Fatalf("page passages = %q, want %q", got, want)
	}
	for _, page := range pages {
		if len(page.lines) > 4 {
			t.Fatalf("page exceeds the line limit: %+v", page)
		}
	}
}

func TestLongParagraphBreaksBetweenSentences(t *testing.T) {
	sentences := []string{"First sentence.", "Second sentence is longer than a line.", "Third sentence ends here."}
	text := strings.Join(sentences, " ")
	got := pagePassages(text, paginate(plainSections(text), 22, 2))
	if !slices.Equal(got, sentences) {
		t.Fatalf("page passages = %q, want %q", got, sentences)
	}
}

func TestOversizedSentenceKeepsAllText(t *testing.T) {
	text := "One sentence that is much taller than this very small terminal pane."
	pages := paginate(plainSections(text), 19, 1)
	got := strings.Join(pagePassages(text, pages), " ")
	if got != text {
		t.Fatalf("joined pages = %q, want %q", got, text)
	}
}

func pagePassages(text string, pages []page) []string {
	var passages []string
	for _, page := range pages {
		passages = append(passages, text[page.start():page.end()])
	}
	return passages
}
