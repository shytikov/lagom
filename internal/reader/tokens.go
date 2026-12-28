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

// randomizedStreamInterval adds a 60–140% timing variation to the
// jitter-adjusted token delay and keeps every tick at least one millisecond.
func randomizedStreamInterval(tokens, speed, jitterChange int, rng randomSource) time.Duration {
	// Multiply the jitter-adjusted delay by a factor between 0.6 and 1.4.
	scale := time.Duration(60 + rng.IntN(81))
	delay := streamInterval(tokens, speed, jitterChange) * scale / 100
	return max(time.Millisecond, delay)
}

type midpointStreamRandom struct{}

// IntN returns the midpoint so duration estimates use deterministic
// average-sized simulated tokens.
func (midpointStreamRandom) IntN(n int) int {
	return n / 2
}

// estimatedStreamDuration approximates a page's stream time from its
// simulated token count and rate, including the initial response delay.
func estimatedStreamDuration(text string, speed, firstBurstTokens int) time.Duration {
	if speed <= 0 {
		return 0
	}
	_, tokens := streamBurst(text, len(text)+1, midpointStreamRandom{})
	remaining := max(0, tokens-firstBurstTokens)
	return responseDelay + time.Duration(remaining)*time.Second/time.Duration(speed)
}

// streamBurst reveals up to tokenLimit tokens without splitting graphemes.
// Changes in script group end a token, even in text without spaces.
func streamBurst(text string, tokenLimit int, rng randomSource) (size, tokens int) {
	cluster, rest, _, state := uniseg.FirstGraphemeClusterInString(text, -1)
	for tokens < tokenLimit && cluster != "" {
		target := tokenTarget(cluster)
		limit := target
		if target > 1 {
			spread := target / 2
			limit += rng.IntN(2*spread+1) - spread
		}
		for count := 0; count < limit; count++ {
			size += len(cluster)
			cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
			if cluster == "" || tokenTarget(cluster) != target {
				break
			}
		}
		tokens++
	}
	return size, tokens
}

// tokenTarget estimates the number of graphemes per simulated token.
// The targets control reading rhythm and are independent of model tokenizers.
func tokenTarget(cluster string) int {
	char, _ := utf8.DecodeRuneInString(cluster)
	switch {
	case unicode.IsSpace(char) || unicode.IsPunct(char) || unicode.IsSymbol(char):
		return 1
	case unicode.Is(unicode.Latin, char):
		return 5
	case unicode.Is(unicode.Cyrillic, char), unicode.Is(unicode.Greek, char):
		return 4
	case unicode.Is(unicode.Han, char), unicode.Is(unicode.Hiragana, char),
		unicode.Is(unicode.Katakana, char), unicode.Is(unicode.Bopomofo, char):
		return 1
	case unicode.Is(unicode.Hangul, char):
		return 2
	default:
		return 3
	}
}
