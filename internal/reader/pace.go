package reader

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
)

// readingPace accumulates words and elapsed time across finished forward
// turns so the ETA estimate is weighted by total reading, not averaged
// over individual pages.
type readingPace struct {
	words   int
	elapsed time.Duration
}

// record adds one turn to the pace sample. Turns with no elapsed time or
// no words are ignored so instant flips and empty pages do not skew it.
func (p *readingPace) record(text string, elapsed time.Duration) {
	if elapsed <= 0 {
		return
	}
	words := countWords(text)
	if words > 0 {
		p.words += words
		p.elapsed += elapsed
	}
}

// countWords counts words containing at least one letter or number, so
// punctuation-only tokens do not inflate the pace.
func countWords(text string) int {
	words := 0
	for rest, state := text, -1; rest != ""; {
		var word string
		word, rest, state = uniseg.FirstWordInString(rest, state)
		if strings.IndexFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0 {
			words++
		}
	}
	return words
}

// wordEndOffsets returns the byte offset just after each counted word,
// the same predicate as countWords, for binary-search word counting.
func wordEndOffsets(text string) []int {
	var ends []int
	for rest, state := text, -1; rest != ""; {
		var word string
		word, rest, state = uniseg.FirstWordInString(rest, state)
		if strings.IndexFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0 {
			ends = append(ends, len(text)-len(rest))
		}
	}
	return ends
}

// Use the total words and elapsed time so short pages don't skew the estimate.
func (p readingPace) wordsPerMinute() int {
	if p.elapsed == 0 {
		return 0
	}
	return max(1, int(math.Round(float64(p.words)/p.elapsed.Minutes())))
}
