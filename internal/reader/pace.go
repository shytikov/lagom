package reader

import (
	"iter"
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

// record adds a turn with positive elapsed time and at least one word.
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
	for range wordEndOffsets(text) {
		words++
	}
	return words
}

// isWord reports whether a token contains at least one letter or number.
func isWord(word string) bool {
	return strings.IndexFunc(word, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	}) >= 0
}

// wordEndOffsets yields the UTF-8 byte offset after each counted word.
func wordEndOffsets(text string) iter.Seq[int] {
	return func(yield func(int) bool) {
		for rest, state := text, -1; rest != ""; {
			var word string
			word, rest, state = uniseg.FirstWordInString(rest, state)
			if isWord(word) && !yield(len(text)-len(rest)) {
				return
			}
		}
	}
}

// wordsPerMinute derives the pace from the accumulated totals, so
// short pages do not skew the estimate. It returns 0 with no sample.
func (p readingPace) wordsPerMinute() int {
	if p.elapsed == 0 {
		return 0
	}
	return max(1, int(math.Round(float64(p.words)/p.elapsed.Minutes())))
}
