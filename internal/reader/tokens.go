package reader

import (
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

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
