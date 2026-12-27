package reader

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	responseDelay   = 280 * time.Millisecond
	labelSpinDelay  = 50 * time.Millisecond
	speedOverlayTTL = 900 * time.Millisecond
	InstantSpeed    = 0
	MinSpeed        = 1
	DefaultSpeed    = 50
	MaxSpeed        = 150
	maxStreamJitter = 45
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

// labelTickMsg advances the session-label animation independently of text.
type labelTickMsg int

type speedOverlayMsg uint64

// randomSource abstracts the model's RNG so token and timing helpers can
// be tested deterministically.
type randomSource interface {
	IntN(int) int
}

// startStream begins revealing the current page: it resets the revealed
// offset to the page start and schedules the first tick after a short
// delay. In instant mode the whole page is revealed at once instead.
func (r *Model) startStream(revealImmediately bool) tea.Cmd {
	if r.current < 0 || r.current >= len(r.pages) {
		r.streaming = false
		return nil
	}
	r.resetSeen()
	r.revealed = r.seen.start
	r.streamID++
	r.workFrame = 0
	r.labelFrame = 0
	r.streamTokens = 1
	r.streamJitter = 0
	if revealImmediately || r.speed == InstantSpeed {
		r.finishStream()
		r.anchorStreamView()
		return nil
	}
	r.revealedAt = time.Time{}
	r.streaming = true
	r.streamStartedAt = time.Now()
	r.planStreamBurst()
	current := r.pages[r.current]
	text := r.book.Sections[current.section].Text[r.revealed:current.end()]
	r.streamDuration = estimatedStreamDuration(text, r.speed, r.burstTokens)
	r.anchorStreamView()
	return tea.Batch(r.streamTick(responseDelay), r.labelTick(labelSpinDelay))
}

// streamTick schedules a tick for the current stream ID. The ID is
// captured now so a later stream does not adopt this tick.
func (r *Model) streamTick(delay time.Duration) tea.Cmd {
	return tick(delay, streamTickMsg(r.streamID))
}

func (r *Model) labelTick(delay time.Duration) tea.Cmd {
	return tick(delay, labelTickMsg(r.streamID))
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
	r.burstBytes, r.burstTokens = streamBurst(text, r.streamTokens, r.rng)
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
// at the ends. It attempts to save the new rate for the next launch.
func (r *Model) changeSpeed(direction int) tea.Cmd {
	if r.speed == InstantSpeed {
		return nil
	}
	index, exact := slices.BinarySearch(streamSpeeds[:], r.speed)
	if exact {
		index += direction
	} else if direction < 0 {
		// BinarySearch returns the next preset for custom launch rates.
		index--
	}
	speed := streamSpeeds[min(len(streamSpeeds)-1, max(0, index))]
	return r.setSpeed(speed)
}

// setSpeed selects a streaming rate, persists it, and shows the speed overlay.
func (r *Model) setSpeed(speed int) tea.Cmd {
	if r.speed != speed {
		r.speed = speed
		r.PersistSession()
	}
	r.speedOverlay = true
	r.speedOverlayID++
	return tick(speedOverlayTTL, speedOverlayMsg(r.speedOverlayID))
}
