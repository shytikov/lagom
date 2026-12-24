package reader

import (
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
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

// streamSpeeds are the presets cycled by changeSpeed, in tok/s.
var streamSpeeds = [...]int{MinSpeed, 2, 5, 10, 20, 35, DefaultSpeed, 75, 100, MaxSpeed}

// weightedBurst is one burst size and its relative weight in
// nextStreamTokens. Weights sum to 100.
type weightedBurst struct{ tokens, weight int }

var streamBurstWeights = [...]weightedBurst{
	{tokens: 1, weight: 60},
	{tokens: 2, weight: 15},
	{tokens: 3, weight: 15},
	{tokens: 4, weight: 7},
	{tokens: 5, weight: 3},
}

// streamTickMsg carries the streamID of the stream it belongs to. Update
// drops ticks whose ID no longer matches, so a tick scheduled by a
// superseded stream cannot reveal text on the new one.
type streamTickMsg int

// randomSource abstracts the model's RNG so token and timing helpers can
// be tested deterministically.
type randomSource interface {
	IntN(int) int
}

// startStream begins revealing the current page: it resets the revealed
// offset to the page start and schedules the first tick after a short
// delay. In instant mode the whole page is revealed at once instead.
func (r *Model) startStream() tea.Cmd {
	if r.current < 0 || r.current >= len(r.pages) {
		r.streaming = false
		return nil
	}
	r.pageAnchor = r.pages[r.current].start()
	r.resetSeen()
	r.revealed = r.pageAnchor
	r.streamID++
	r.workFrame = 0
	r.streamTokens = 1
	r.streamJitter = 0
	if r.instant {
		r.revealed = r.pages[r.current].end()
		r.revealedAt = time.Now()
		r.streaming = false
		r.anchorStreamView()
		return nil
	}
	r.streaming = true
	r.planStreamBurst()
	r.anchorStreamView()
	return r.streamTick(responseDelay)
}

// streamTick schedules a tick for the current stream ID. The ID is
// captured now so a later stream does not adopt this tick.
func (r *Model) streamTick(delay time.Duration) tea.Cmd {
	id := r.streamID
	return tea.Tick(delay, func(time.Time) tea.Msg { return streamTickMsg(id) })
}

// advanceStream reveals the bytes planned by the previous planStreamBurst
// and schedules the next burst. Finishing the page ends the stream.
func (r *Model) advanceStream() tea.Cmd {
	current := r.pages[r.current]
	r.revealed += r.burstBytes
	if r.revealed >= current.end() {
		r.finishStream()
		return nil
	}
	nextJitter := r.rng.IntN(2*maxStreamJitter+1) - maxStreamJitter
	delay := randomizedStreamInterval(r.burstTokens, r.speed, nextJitter-r.streamJitter, r.rng)
	r.streamJitter = nextJitter
	r.streamTokens = nextStreamTokens(r.speed, r.rng)
	r.planStreamBurst()
	return r.streamTick(delay)
}

// planStreamBurst computes the next burst (bytes and token count) from
// the text between the revealed offset and the page end.
func (r *Model) planStreamBurst() {
	if r.current < 0 || r.current >= len(r.pages) {
		r.burstBytes, r.burstTokens = 0, 0
		return
	}
	current := r.pages[r.current]
	text := r.book.Sections[current.section].Text[r.revealed:current.end()]
	r.burstBytes, r.burstTokens = streamBurst(text, r.streamTokens, r.tokenRunes, r.rng)
}

// nextStreamTokens picks how many tokens the next burst reveals.
func nextStreamTokens(speed int, rng randomSource) int {
	// At slow rates, release single tokens so the text doesn't sit still for seconds.
	if speed < 10 {
		return 1
	}
	// Favor short bursts, with occasional phrase-sized releases.
	roll := rng.IntN(100)
	cumulative := 0
	for _, burst := range streamBurstWeights {
		cumulative += burst.weight
		if roll < cumulative {
			return burst.tokens
		}
	}
	return streamBurstWeights[len(streamBurstWeights)-1].tokens
}

// streamInterval converts a token count at the given rate into a delay,
// shifted by a jitter offset relative to the previous burst's offset.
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

// standaloneToken reports whether a grapheme cluster is its own token:
// any cluster containing a punctuation or whitespace rune.
func standaloneToken(cluster string) bool {
	for _, char := range cluster {
		if unicode.IsPunct(char) || unicode.IsSpace(char) {
			return true
		}
	}
	return false
}

// variableTokenRunes picks a rune count for the next text token, spread
// evenly around the target and clamped to what remains.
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

// finishStream reveals the whole current page and stops ticking,
// stamping revealedAt so pace measures reading, not streaming.
func (r *Model) finishStream() {
	if r.current >= 0 && r.current < len(r.pages) {
		r.revealed = r.pages[r.current].end()
		r.revealedAt = time.Now()
	}
	r.streaming = false
}

// changeSpeed moves to the next preset in the given direction, clamping
// at the ends. A custom launch rate snaps to the nearest preset in that
// direction instead of jumping past it.
func (r *Model) changeSpeed(direction int) {
	index, exact := slices.BinarySearch(streamSpeeds[:], r.speed)
	if exact {
		index += direction
	} else if direction < 0 {
		// BinarySearch returns the next preset for custom launch rates.
		index--
	}
	r.speed = streamSpeeds[min(len(streamSpeeds)-1, max(0, index))]
}
