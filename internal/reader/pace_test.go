package reader

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/shytikov/lagom/internal/epub"
)

func TestReadingPaceTracksCompletedForwardTurns(t *testing.T) {
	book := epub.Book{Sections: plainSections("One two three four.", "Five six seven eight nine ten.", "Third page.")}
	model := New(book, DefaultTokenRunes, DefaultSpeed)
	model.resize(80, 20)
	start := time.Date(2026, 12, 20, 12, 30, 0, 0, time.Local)
	model.turnAt = start
	model.finishStream()

	model.turnPage(1, start.Add(30*time.Second))
	model.finishStream()
	if got := model.pace.wordsPerMinute(); got != 8 {
		t.Fatalf("pace after four words in 30 seconds = %d wpm, want 8", got)
	}
	view := ansi.Strip(model.View().Content)
	rows := strings.Split(view, "\n")
	if !strings.Contains(view, "finish in ~") || strings.Contains(rows[len(rows)-1], "wpm") {
		t.Fatal("the history should show its finish estimate, not the raw pace")
	}

	model.turnPage(2, start.Add(time.Minute))
	model.finishStream()
	if got := model.pace.wordsPerMinute(); got != 10 {
		t.Fatalf("pace after ten words in one minute = %d wpm, want 10", got)
	}
	model.turnPage(1, start.Add(2*time.Minute))
	model.startStream()
	model.advanceStream()
	model.turnPage(2, start.Add(3*time.Minute))
	if got := model.pace.wordsPerMinute(); got != 10 {
		t.Fatalf("rewinds and unfinished pages changed the estimate to %d wpm", got)
	}
}
