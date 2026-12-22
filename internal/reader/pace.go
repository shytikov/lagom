package reader

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
)

type readingPace struct {
	words   int
	elapsed time.Duration
}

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
