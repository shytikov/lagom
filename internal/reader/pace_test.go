package reader

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/epub"
)

func TestPaceIgnoresStreamingTime(t *testing.T) {
	book := epub.Book{Sections: plainSections("One two three four.", "Five six seven eight nine ten.")}
	model := New(book, DefaultTokenRunes, DefaultSpeed)
	model.resize(80, 20)
	start := time.Date(2026, 12, 20, 12, 30, 0, 0, time.Local)
	// The page streamed for ten minutes, then was read for thirty seconds.
	model.turnAt = start.Add(-10 * time.Minute)
	model.finishStream()
	model.revealedAt = start
	model.turnPage(1, start.Add(30*time.Second), false)
	if got := model.pace.wordsPerMinute(); got != 8 {
		t.Fatalf("pace = %d wpm, want 8 (four words in thirty seconds of reading)", got)
	}
}

func TestReadingPaceTracksCompletedForwardTurns(t *testing.T) {
	para := strings.TrimSpace(strings.Repeat("word ", 100))
	book := epub.Book{Sections: plainSections(para+"\n\n"+para+"\n\n"+para, strings.Repeat("word ", 100))}
	model := New(book, DefaultTokenRunes, DefaultSpeed)
	model.resize(80, 20)
	if len(model.pages) != 4 {
		t.Fatalf("pages = %d, want four 100-word pages", len(model.pages))
	}
	start := time.Date(2026, 12, 20, 12, 30, 0, 0, time.Local)
	model.turnAt = start
	model.finishStream()
	model.revealedAt = start

	// First page: 100 words in 30 seconds. The ETA is for the rest of
	// the chapter (200 words), not the book (300 words).
	model.turnPage(1, start.Add(30*time.Second), false)
	model.finishStream()
	model.revealedAt = start.Add(30 * time.Second)
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("pace after 100 words in 30 seconds = %d wpm, want 200", got)
	}
	if got := model.history[0].finishIn; got != 60*time.Second {
		t.Fatalf("chapter ETA after first page = %v, want 1m for 200 words at 200 wpm", got)
	}
	view := ansi.Strip(model.View().Content)
	rows := strings.Split(view, "\n")
	if !strings.Contains(view, "chapter in ~") || strings.Contains(rows[len(rows)-1], "wpm") {
		t.Fatal("the history should show its chapter finish estimate, not the raw pace")
	}

	model.turnPage(2, start.Add(time.Minute), false)
	model.finishStream()
	model.revealedAt = start.Add(time.Minute)
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("pace after 200 words in one minute = %d wpm, want 200", got)
	}
	if got := model.history[1].finishIn; got != 30*time.Second {
		t.Fatalf("chapter ETA after second page = %v, want 30s for 100 words at 200 wpm", got)
	}
	model.turnPage(1, start.Add(2*time.Minute), false)
	model.startStream()
	model.advanceStream()
	model.turnPage(2, start.Add(3*time.Minute), true) // Still streaming: no pace sample.
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("rewinds and unfinished pages changed the estimate to %d wpm", got)
	}
}
