package reader

import (
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

const (
	responseDelay     = 280 * time.Millisecond
	MinSpeed          = 1
	DefaultSpeed      = 50
	MaxSpeed          = 150
	DefaultTokenRunes = 5
	maxStreamJitter   = 45
)

var streamSpeeds = [...]int{MinSpeed, 2, 5, 10, 20, 35, DefaultSpeed, 75, 100, MaxSpeed}

type streamTickMsg int

type randomSource interface {
	IntN(int) int
}

func (r *Model) startStream() tea.Cmd {
	r.pageAnchor = r.pages[r.current].start()
	r.seen = textLine{start: r.pageAnchor, end: r.pageAnchor}
	r.revealed = r.pageAnchor
	r.streamID++
	r.streamTokens = 1
	r.streamJitter = 0
	r.streaming = true
	return r.streamTick(responseDelay)
}

func (r *Model) streamTick(delay time.Duration) tea.Cmd {
	id := r.streamID
	return tea.Tick(delay, func(time.Time) tea.Msg { return streamTickMsg(id) })
}

func (r *Model) advanceStream() tea.Cmd {
	current := r.pages[r.current]
	text := r.book.Sections[current.section].Text[r.revealed:current.end()]
	size, tokens := streamBurst(text, r.streamTokens, r.tokenRunes, r.rng)
	r.revealed += size
	if r.revealed >= current.end() {
		r.finishStream()
		return nil
	}
	nextJitter := r.rng.IntN(2*maxStreamJitter+1) - maxStreamJitter
	delay := randomizedStreamInterval(tokens, r.speed, nextJitter-r.streamJitter, r.rng)
	r.streamJitter = nextJitter
	r.streamTokens = nextStreamTokens(r.speed, r.rng)
	return r.streamTick(delay)
}

func nextStreamTokens(speed int, rng randomSource) int {
	// At slow rates, release single tokens so the text doesn't sit still for seconds.
	if speed < 10 {
		return 1
	}
	// Mix short and longer deltas like a live stream: most updates stay small,
	// with occasional phrase-sized bursts that make the cadence less uniform.
	switch rand.IntN(100) {
	case 0, 1, 2:
		return 5
	case 3, 4, 5, 6, 7, 8, 9:
		return 4
	case 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24:
		return 3
	case 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39:
		return 2
	default:
		return 1
	}
}

func streamInterval(tokens, speed, jitterChange int) time.Duration {
	rate := time.Duration(speed)
	nominal := time.Duration(tokens) * time.Second / rate
	// Use a difference of offsets so a late release shortens the following gap
	// rather than adding delay to every token.
	jitterUnit := min(time.Second/rate/100, time.Millisecond)
	return nominal + time.Duration(jitterChange)*jitterUnit
}

func randomizedStreamInterval(tokens, speed, jitterChange int, rng randomSource) time.Duration {
	// Vary each burst's duration from 60% to 140% of nominal. The midpoint
	// stays at the selected rate while individual bursts feel less mechanical.
	scale := time.Duration(60 + rng.IntN(81))
	delay := streamInterval(tokens, speed, jitterChange) * scale / 100
	return max(time.Millisecond, delay)
}

// streamBurst reveals up to tokenLimit tokens. Punctuation and whitespace each
// form their own token; other text tokens vary around the configured rune size.
func streamBurst(text string, tokenLimit, targetRunes int, rng randomSource) (size, tokens int) {
	graphemes := uniseg.NewGraphemes(text)
	pending := ""
	hasPending := false
	nextCluster := func() (string, bool) {
		if hasPending {
			hasPending = false
			return pending, true
		}
		if graphemes.Next() {
			return graphemes.Str(), true
		}
		return "", false
	}
	for tokens < tokenLimit {
		cluster, ok := nextCluster()
		if !ok {
			break
		}
		if standaloneToken(cluster) {
			size += len(cluster)
			tokens++
			continue
		}
		limit := variableTokenRunes(targetRunes, len(text), rng)
		runes := 0
		for {
			size += len(cluster)
			runes += utf8.RuneCountInString(cluster)
			if runes >= limit {
				break
			}
			cluster, ok = nextCluster()
			if !ok {
				break
			}
			if standaloneToken(cluster) {
				pending = cluster
				hasPending = true
				break
			}
		}
		tokens++
	}
	return size, tokens
}

func standaloneToken(cluster string) bool {
	for _, char := range cluster {
		if unicode.IsPunct(char) || unicode.IsSpace(char) {
			return true
		}
	}
	return false
}

func variableTokenRunes(targetRunes, availableRunes int, rng randomSource) int {
	targetRunes = min(max(1, targetRunes), max(1, availableRunes))
	if targetRunes == 1 {
		return 1
	}
	spread := max(1, targetRunes/2)
	minimum := max(1, targetRunes-spread)
	maximum := min(availableRunes, targetRunes+spread)
	return minimum + rng.IntN(maximum-minimum+1)
}

func (r *Model) finishStream() {
	if r.current >= 0 && r.current < len(r.pages) {
		r.revealed = r.pages[r.current].end()
	}
	r.streaming = false
}

func (r *Model) changeSpeed(direction int) {
	index, exact := slices.BinarySearch(streamSpeeds[:], r.speed)
	// A custom launch rate can sit between two keyboard presets.
	if exact || direction < 0 {
		index += direction
	}
	r.speed = streamSpeeds[min(len(streamSpeeds)-1, max(0, index))]
}
