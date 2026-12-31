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
func (m *Model) startStream(revealImmediately bool) tea.Cmd {
	if m.current < 0 || m.current >= len(m.pages) {
		m.streaming = false
		return nil
	}
	m.resetSeen()
	m.revealed = m.seen.start
	// Bump before scheduling so any tick from the previous page or model is stale.
	m.streamID++
	m.labelFrame = 0
	m.streamTokens = 1
	m.streamJitter = 0
	if revealImmediately || m.speed == InstantSpeed {
		m.finishStream()
		m.anchorStreamView()
		return nil
	}
	m.revealedAt = time.Time{}
	m.streaming = true
	m.streamStartedAt = time.Now()
	m.planStreamBurst()
	current := m.pages[m.current]
	text := m.book.Sections[current.section].Text[m.revealed:current.end()]
	m.streamDuration = estimatedStreamDuration(text, m.speed, m.burstTokens)
	m.anchorStreamView()
	return tea.Batch(m.streamTick(responseDelay), m.labelTick(labelSpinDelay))
}

// streamTick schedules a tick for the current stream ID. The ID is
// captured now so a later stream does not adopt this tick.
func (m *Model) streamTick(delay time.Duration) tea.Cmd {
	return tick(delay, streamTickMsg(m.streamID))
}

func (m *Model) labelTick(delay time.Duration) tea.Cmd {
	return tick(delay, labelTickMsg(m.streamID))
}

// advanceStream reveals the bytes planned by the previous planStreamBurst
// and schedules the next burst. Finishing the page ends the stream.
func (m *Model) advanceStream() tea.Cmd {
	current := m.pages[m.current]
	if m.burstBytes <= 0 {
		// No burst was planned (for example, the page already ended).
		// Finish instead of scheduling a tick that can never advance.
		m.finishStream()
		return nil
	}
	m.revealed += m.burstBytes
	if m.revealed >= current.end() {
		m.finishStream()
		return nil
	}
	nextJitter := m.rng.IntN(2*maxStreamJitter+1) - maxStreamJitter
	delay := randomizedStreamInterval(m.burstTokens, m.speed, nextJitter-m.streamJitter, m.rng)
	m.streamJitter = nextJitter
	m.streamTokens = nextStreamTokens(m.speed, m.rng)
	m.planStreamBurst()
	return m.streamTick(delay)
}

// planStreamBurst computes the next burst (bytes and token count) from
// the text between the revealed offset and the page end.
func (m *Model) planStreamBurst() {
	if m.current < 0 || m.current >= len(m.pages) {
		m.burstBytes, m.burstTokens = 0, 0
		return
	}
	current := m.pages[m.current]
	text := m.book.Sections[current.section].Text[m.revealed:current.end()]
	m.burstBytes, m.burstTokens = streamBurst(text, m.streamTokens, m.rng)
}

// finishStream reveals the whole current page and stops ticking,
// stamping revealedAt so pace measures reading, not streaming.
func (m *Model) finishStream() {
	if m.current >= 0 && m.current < len(m.pages) {
		m.revealed = m.pages[m.current].end()
		m.revealedAt = time.Now()
	}
	m.streaming = false
}

// changeSpeed moves to the next preset in the given direction, clamping
// at the ends. It attempts to save the new rate for the next launch.
func (m *Model) changeSpeed(direction int) tea.Cmd {
	if m.speed == InstantSpeed {
		return nil
	}
	index, exact := slices.BinarySearch(streamSpeeds[:], m.speed)
	if exact {
		index += direction
	} else if direction < 0 {
		// BinarySearch returns the next preset for custom launch rates.
		index--
	}
	speed := streamSpeeds[min(len(streamSpeeds)-1, max(0, index))]
	return m.setSpeed(speed)
}

// setSpeed selects a streaming rate, persists it, and shows the speed overlay.
func (m *Model) setSpeed(speed int) tea.Cmd {
	if m.speed != speed {
		m.speed = speed
		m.PersistSession()
	}
	m.overlays.speed.open = true
	m.overlays.speed.id++
	return tick(speedOverlayTTL, speedOverlayMsg(m.overlays.speed.id))
}
