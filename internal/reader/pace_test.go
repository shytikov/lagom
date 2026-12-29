package reader

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func TestPaceIgnoresStreamingTime(t *testing.T) {
	book := publication.Contents{Sections: plainSections("One two three four.", "Five six seven eight nine ten.")}
	model := New(book, sessions.State{}, DefaultSpeed)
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
	book := publication.Contents{Sections: plainSections(para+"\n\n"+para+"\n\n"+para, strings.Repeat("word ", 100))}
	model := New(book, sessions.State{}, DefaultSpeed)
	model.resize(80, 20)
	if len(model.pages) != 4 {
		t.Fatalf("pages = %d, want four 100-word pages", len(model.pages))
	}
	start := time.Date(2026, 12, 20, 12, 30, 0, 0, time.Local)
	model.turnAt = start
	model.finishStream()
	model.revealedAt = start

	// After 100 words in 30 seconds, the book has 300 words left,
	// including the 100 words in the following chapter.
	model.turnPage(1, start.Add(30*time.Second), false)
	model.finishStream()
	model.revealedAt = start.Add(30 * time.Second)
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("pace after 100 words in 30 seconds = %d wpm, want 200", got)
	}
	if got := model.history[0].finishBookIn; got != 90*time.Second {
		t.Fatalf("book ETA after first page = %v, want 90s for 300 words at 200 wpm", got)
	}
	if got := model.history[0].finishChapterIn; got != time.Minute {
		t.Fatalf("chapter ETA after first page = %v, want 1m for 200 words at 200 wpm", got)
	}
	view := ansi.Strip(model.View().Content)
	rows := strings.Split(view, "\n")
	if !strings.Contains(view, "finishing chapter in ~1m") || !strings.Contains(view, "book in ~2m") || strings.Contains(rows[len(rows)-1], "wpm") {
		t.Fatal("the history should show chapter and book ETAs while the footer stays free of pace metrics")
	}

	model.turnPage(2, start.Add(time.Minute), false)
	model.finishStream()
	model.revealedAt = start.Add(time.Minute)
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("pace after 200 words in one minute = %d wpm, want 200", got)
	}
	if got := model.history[1].finishBookIn; got != time.Minute {
		t.Fatalf("book ETA after second page = %v, want 1m for 200 words at 200 wpm", got)
	}
	if got := model.projectedFinish(readingTurn{section: 1, text: para}); got != 0 {
		t.Fatalf("book ETA after the final chapter = %v, want zero", got)
	}
	if got := model.projectedChapterFinish(readingTurn{section: 1, text: para}); got != 0 {
		t.Fatalf("chapter ETA after the final chapter = %v, want zero", got)
	}
	model.turnPage(1, start.Add(2*time.Minute), false)
	model.startStream(false)
	model.advanceStream()
	model.turnPage(2, start.Add(3*time.Minute), true) // Still streaming: no pace sample.
	if got := model.pace.wordsPerMinute(); got != 200 {
		t.Fatalf("rewinds and unfinished pages changed the estimate to %d wpm", got)
	}
}
