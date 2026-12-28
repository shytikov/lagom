package reader

import (
	"slices"
	"strings"
	"testing"

	"github.com/shytikov/lagom/internal/publication"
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

func TestChapterHeadingStartsAtTopOfPage(t *testing.T) {
	opening := "Opening chapter has a few lines of text."
	chapter := "Second chapter"
	body := "This chapter starts on its own page."
	text := strings.Join([]string{opening, chapter, body}, "\n\n")
	headingStart := len(opening) + 2
	section := publication.Section{
		Text: text,
		Headings: []publication.Heading{{
			Start: headingStart,
			End:   headingStart + len(chapter),
			Level: 1,
		}},
	}

	pages := paginate([]publication.Section{section}, 80, 12)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want one page per chapter, got %+v", len(pages), pages)
	}
	if got := pages[1].start(); got != headingStart {
		t.Fatalf("second chapter starts at byte %d on its page, want %d", got, headingStart)
	}
}

func TestReplyTargetEndsAtParagraphBoundary(t *testing.T) {
	paragraph := func(count int) string {
		return strings.TrimSpace(strings.Repeat("word ", count))
	}
	first, second, third, fourth := paragraph(60), paragraph(60), paragraph(60), paragraph(20)
	text := strings.Join([]string{first, second, third, fourth}, "\n\n")
	pages := paginate(plainSections(text), 1000, 8)
	got := pagePassages(text, pages)
	want := []string{strings.Join([]string{first, second, third}, "\n\n"), fourth}
	if !slices.Equal(got, want) {
		t.Fatalf("reply passages = %q, want paragraphs grouped through the 155-word target: %q", got, want)
	}
}

func TestSingleLongParagraphEndsAsAWholeReply(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("word ", pageWordTarget+15))
	pages := paginate(plainSections(text), 2000, 2)
	if got := pagePassages(text, pages); !slices.Equal(got, []string{text}) {
		t.Fatalf("long paragraph pages = %q, want the complete paragraph in one reply", got)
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
