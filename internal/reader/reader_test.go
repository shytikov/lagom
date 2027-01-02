package reader

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/sessions"
)

func textKey(text string) tea.KeyPressMsg {
	code := tea.KeyExtended
	if len([]rune(text)) == 1 {
		code = []rune(text)[0]
	}
	return tea.KeyPressMsg{Code: code, Text: text}
}

func seededRandom(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed+1))
}

func plainSections(texts ...string) []publication.Section {
	sections := make([]publication.Section, len(texts))
	for i, text := range texts {
		sections[i].Text = text
	}
	return sections
}

func applyWindowSize(model tea.Model, width, height int) tea.Model {
	previous := model.(Model)
	model, _ = model.Update(tea.WindowSizeMsg{Width: width, Height: height})
	if len(previous.pages) > 0 {
		current := model.(Model)
		model, _ = model.Update(resizeDebounceMsg{
			id: current.resizeID, size: tea.WindowSizeMsg{Width: width, Height: height},
		})
	}
	return model
}

func TestResizeAppliesOnlyLatestScheduledSize(t *testing.T) {
	book := publication.Contents{Sections: plainSections("A page with enough text to read.")}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 20)
	model, first := model.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	model, latest := model.Update(tea.WindowSizeMsg{Width: 45, Height: 14})
	if first == nil || latest == nil {
		t.Fatal("resizes after initial layout should schedule a reflow")
	}
	model, _ = model.Update(first())
	if r := model.(Model); r.width != 80 || r.height != 20 {
		t.Fatalf("stale resize changed the size to %dx%d", r.width, r.height)
	}
	model, _ = model.Update(latest())
	if r := model.(Model); r.width != 45 || r.height != 14 {
		t.Fatalf("latest resize gave %dx%d, want 45x14", r.width, r.height)
	}
}

func TestReaderStagesStreamsAndResizes(t *testing.T) {
	paragraph := strings.TrimSpace(strings.Repeat("These words come from the book. 世界 👩‍💻 ", 10))
	content := strings.Repeat(paragraph+"\n\n", 12)
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections(content, "Second chapter.")}, sessions.State{}, DefaultSpeed))
	update := func(msg tea.Msg) Model {
		t.Helper()
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			model = applyWindowSize(model, size.Width, size.Height)
			return model.(Model)
		}
		model, _ = model.Update(msg)
		return model.(Model)
	}

	r := update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if !r.streaming || r.revealed != 0 {
		t.Fatal("first page should be ready to stream")
	}
	if view := ansi.Strip(r.View().Content); strings.Contains(view, "Reading…") || strings.Contains(view, "These words") {
		t.Fatal("the response should not show a placeholder or unrevealed book text")
	}
	r = update(streamTickMsg(r.streamID))
	if r.revealed <= r.pages[0].start() || r.revealed >= r.pages[0].end() {
		t.Fatal("first tick should reveal part of the page")
	}
	if !strings.Contains(strings.Join(r.liveTurnRows(), ""), "█") {
		t.Fatal("the streaming marker should follow the text as soon as the response begins")
	}
	r = update(tea.KeyPressMsg{Code: tea.KeyDown})
	if r.current != 1 || !r.streaming || r.turnAt.IsZero() {
		t.Fatal("Down should immediately start streaming the next page without a prompt")
	}
	view := ansi.Strip(r.View().Content)
	if !strings.Contains(view, "Example") || strings.Contains(view, "Let’s read") {
		t.Fatal("the composer should show book information instead of a generated prompt")
	}
	anchor := r.pages[r.current].start()
	r = update(tea.WindowSizeMsg{Width: 45, Height: 16})
	current := r.pages[r.current]
	if current.start() > anchor || current.end() < anchor {
		t.Fatal("resizing should keep the prior reading position on screen")
	}
	r = update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if r.streaming || r.revealed != current.end() {
		t.Fatal("Enter should reveal the rest of the page")
	}
	if strings.Contains(ansi.Strip(r.View().Content), "█") {
		t.Fatal("the streaming marker should disappear when the response completes")
	}
	rows := strings.Split(r.View().Content, "\n")
	if len(rows) != r.height {
		t.Fatalf("view has %d rows, want %d", len(rows), r.height)
	}
	for _, row := range rows {
		if ansi.StringWidth(row) > r.width {
			t.Fatalf("row exceeds terminal width: %q", row)
		}
	}

	r = update(tea.WindowSizeMsg{Width: 160, Height: 20})
	current = r.pages[r.current]
	if current.start() > anchor || current.end() < anchor {
		t.Fatal("resizing repeatedly should keep the original reading position on screen")
	}
	rows = strings.Split(r.View().Content, "\n")
	if got := strings.TrimLeft(ansi.Strip(rows[r.height-2]), " "); ansi.StringWidth(got) != r.frameWidth() || strings.Trim(got, "─╶╴┌┐┬┤┘") != "" {
		t.Fatalf("composer divider should be a full-width progress bar, got %q", got)
	}
	firstLine := current.lines[0]
	if width := ansi.StringWidth(content[firstLine.start:firstLine.end]); width <= 86 {
		t.Fatalf("book text should reflow across the wider pane, got %d columns", width)
	}

	r = update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if current := r.pages[r.current]; r.current != 1 || current.start() != anchor {
		t.Fatal("restoring the original terminal size should restore the original page")
	}

	r = update(tea.KeyPressMsg{Code: tea.KeyUp})
	if r.current != 1 || r.historyTop < 0 || r.streaming {
		t.Fatal("Up should revisit the archived previous page in place")
	}
}

func TestBlockquoteAddsLeftRuleToEveryWrappedLine(t *testing.T) {
	quoted := strings.Repeat("Quoted words wrap into another display line. ", 6)
	text := "An ordinary paragraph.\n\n" + quoted
	quoteStart := len("An ordinary paragraph.\n\n")
	book := publication.Contents{Sections: []publication.Section{{
		Text: text, Quotes: []publication.QuoteSpan{{Start: quoteStart, End: quoteStart + len(quoted)}},
	}}}
	model := tea.Model(New(book, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 42, 16)
	r := model.(Model)
	r.current = r.pageContaining(0, quoteStart)
	r.revealed = r.pages[r.current].end()
	r.streaming = false
	r.streamTopValid = false
	r.liveCache = nil
	view := ansi.Strip(r.View().Content)
	quotedLines := 0
	for _, line := range strings.Split(view, "\n") {
		if !strings.Contains(line, "│ ") {
			continue
		}
		quotedLines++
		if ansi.StringWidth(line) > 42 {
			t.Fatalf("quoted line exceeds terminal width: %q", line)
		}
	}
	if quotedLines < 2 {
		t.Fatalf("quoted text wrapped to %d lines, want at least two: %q", quotedLines, view)
	}
	if strings.Contains(text, "│") {
		t.Fatal("quote marker should not be inserted into publication text")
	}
	quoteEnd := quoteStart + len(quoted)
	if quoteContains(book.Sections[0].Quotes, quoteEnd, quoteEnd) {
		t.Fatal("the empty line after a blockquote should not get a quote rule")
	}
}

func TestInstantModeRevealsPagesWithoutStreaming(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("First page.", "Second page.")}, sessions.State{}, InstantSpeed))
	model, cmd := model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	reading := model.(Model)
	if cmd != nil || reading.streaming || reading.revealed != reading.pages[0].end() {
		t.Fatalf("initial instant page = revealed %d/%d, streaming %t, command %t", reading.revealed, reading.pages[0].end(), reading.streaming, cmd != nil)
	}
	if !strings.Contains(ansi.Strip(reading.View().Content), "First page.") {
		t.Fatal("instant mode should show the first page immediately")
	}
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	reading = model.(Model)
	if cmd != nil || reading.current != 1 || reading.streaming || reading.revealed != reading.pages[1].end() {
		t.Fatalf("next instant page = current %d, revealed %d/%d, streaming %t, command %t", reading.current, reading.revealed, reading.pages[1].end(), reading.streaming, cmd != nil)
	}
}

func TestSpeedRangeSelectsPlaybackMode(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First page.")}
	for _, test := range []struct {
		speed int
		want  int
	}{
		{MinSpeed, MinSpeed},
		{MaxSpeed, MaxSpeed},
		{MinSpeed - 2, InstantSpeed},
		{InstantSpeed, InstantSpeed},
		{MaxSpeed + 1, InstantSpeed},
	} {
		model := New(book, sessions.State{}, test.speed)
		cmd := model.resize(80, 20)
		streams := test.want != InstantSpeed
		if model.streaming != streams || (cmd != nil) != streams || model.Session().Speed != test.want {
			t.Errorf("speed %d: streaming = %t, command scheduled = %t, saved speed = %d; want streaming = %t and saved speed = %d",
				test.speed, model.streaming, cmd != nil, model.Session().Speed, streams, test.want)
		}
		if !streams {
			model.changeSpeed(1)
			if model.speed != InstantSpeed {
				t.Errorf("speed shortcut changed instant mode to %d tok/s", model.speed)
			}
		}
	}
}

func TestRRestreamsCurrentTurnFromStart(t *testing.T) {
	book := publication.Contents{Sections: plainSections("First turn.", "The current turn has enough text to stream again.")}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if cmd == nil {
		t.Fatal("moving to the second turn should start a stream")
	}
	before := model.(Model)
	model, cmd = model.Update(textKey("r"))
	after := model.(Model)
	if cmd == nil || !after.streaming || after.current != before.current || after.revealed != after.pages[after.current].start() {
		t.Fatalf("r should restart the current stream from its start, got current=%d revealed=%d streaming=%t", after.current, after.revealed, after.streaming)
	}
	if after.streamID != before.streamID+1 || after.historyTop != -1 || len(after.history) != len(before.history) {
		t.Fatal("re-streaming should clear history browsing and avoid archiving a duplicate turn")
	}
}

func TestEqualsResetsStreamingSpeedToDefault(t *testing.T) {
	model := tea.Model(New(publication.Contents{Sections: plainSections("A turn.")}, sessions.State{}, 100))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("="))
	if r := model.(Model); r.speed != DefaultSpeed || !r.overlays.speed.open {
		t.Fatalf("= should reset streaming speed to %d tok/s, got %d", DefaultSpeed, r.speed)
	}

	model = tea.Model(New(publication.Contents{Sections: plainSections("A turn.")}, sessions.State{}, InstantSpeed))
	model = applyWindowSize(model, 80, 20)
	model, _ = model.Update(textKey("="))
	if r := model.(Model); r.speed != DefaultSpeed {
		t.Fatalf("= should return instant mode to the default %d tok/s, got %d", DefaultSpeed, r.speed)
	}
}

func TestPromptShowsSessionLabelWhileStreaming(t *testing.T) {
	model := New(publication.Contents{
		Title:    "Example with a very long title",
		Sections: plainSections("First page."),
	}, sessions.State{ID: "deadbeef"}, DefaultSpeed)
	model.resize(minWidth, minHeight)
	updated, _ := model.Update(textKey("+"))
	model = updated.(Model)
	model.streamDuration = time.Hour
	prompt := func() string {
		rows := strings.Split(ansi.Strip(model.View().Content), "\n")
		return rows[len(rows)-3]
	}
	got := prompt()
	streamingLabel := model.streamingSessionLabel()
	if !strings.HasPrefix(got, "  ❯ Example") || !strings.Contains(got, "…") || !strings.HasSuffix(got, streamingLabel) || ansi.StringWidth(streamingLabel) != len("deadbeef") || ansi.StringWidth(got) > minWidth {
		t.Fatalf("streaming prompt = %q, want book and session within %d cells", got, minWidth)
	}
	model.finishStream()
	if got := prompt(); !strings.HasPrefix(got, "  ❯ Example") || !strings.HasSuffix(got, "deadbeef") {
		t.Fatalf("idle prompt = %q, want book and session", got)
	}
	model.historyTop = 0
	if got := prompt(); !strings.HasSuffix(got, "deadbeef") {
		t.Fatalf("history prompt = %q, want session ID", got)
	}
}

type midpointRandom struct{}

func (midpointRandom) IntN(n int) int {
	return n / 2
}

func TestStreamBurstAdaptsToScriptAndKeepsGraphemesWhole(t *testing.T) {
	for _, sample := range []struct {
		text, prefix string
		limit        int
	}{
		{"alphabetical", "alpha", 1},
		{"e\u0301clair", "e\u0301clai", 1},
		{"Приветмир", "Прив", 1},
		{"αλφάβητο", "αλφά", 1},
		{"漢字仮名", "漢", 1},
		{"ひらがな", "ひ", 1},
		{"カタカナ", "カ", 1},
		{"안녕하세요", "안녕", 1},
		{"العربية", "الع", 1},
		{"abПривет", "abПрив", 2},
		{"ab世界", "ab世", 2},
		{"hello world", "hello ", 2},
		{",!", ",", 1},
		{"👩‍💻x", "👩‍💻", 1},
	} {
		size, tokens := streamBurst(sample.text, sample.limit, midpointRandom{})
		if got := sample.text[:size]; got != sample.prefix || tokens != sample.limit {
			t.Errorf("burst for %q = %q (%d tokens), want %q (%d tokens)", sample.text, got, tokens, sample.prefix, sample.limit)
		}
	}
}

func TestEnterAndBackspaceNavigation(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("First page.", "Second page.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if r := model.(Model); r.current != 0 || !r.streaming {
		t.Fatal("Backspace at the start should leave the opening stream alone")
	}
	for _, step := range []struct {
		key  rune
		page int
	}{
		{tea.KeyEnter, 0},
		{tea.KeyEnter, 1},
		{tea.KeyEnter, 1},
	} {
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyPressMsg{Code: step.key})
		r := model.(Model)
		if cmd != nil || r.current != step.page || r.streaming || r.revealed != r.pages[step.page].end() {
			t.Fatalf("%v should reveal page %d immediately, got page %d (streaming: %t)", step.key, step.page, r.current, r.streaming)
		}
	}
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	r := model.(Model)
	if cmd != nil || r.current != 1 || r.historyTop != r.history[0].firstRow || r.streaming {
		t.Fatal("Backspace should match Up and review the previous turn")
	}
}

func TestChangeSpeedFromCustomLaunchRate(t *testing.T) {
	for _, test := range []struct {
		start, direction, want int
	}{
		{start: 60, direction: -1, want: 50},
		{start: 60, direction: 1, want: 75},
		{start: 25, direction: -1, want: 20},
		{start: 25, direction: 1, want: 35},
	} {
		model := New(publication.Contents{}, sessions.State{}, test.start)
		model.changeSpeed(test.direction)
		if model.speed != test.want {
			t.Errorf("speed %d with direction %d = %d, want %d", test.start, test.direction, model.speed, test.want)
		}
	}
}

func TestEmptyBookResizeDoesNotStartStream(t *testing.T) {
	model := New(publication.Contents{}, sessions.State{}, DefaultSpeed)
	if cmd := model.resize(80, 20); cmd != nil || len(model.pages) != 0 || model.streaming {
		t.Fatalf("empty book resize = pages %d, streaming %t, command %t; want no pages or stream", len(model.pages), model.streaming, cmd != nil)
	}
	_ = model.View()
}

func TestTranscriptWindowHoldsAnchorForCurrentResponse(t *testing.T) {
	model := New(publication.Contents{}, sessions.State{}, DefaultSpeed)
	model.width, model.height = 80, 20
	model.streamTop, model.streamTopValid = 88, true
	start, visibleHeight := model.transcriptWindow(100)
	if start != 88 || visibleHeight != 15 {
		t.Fatalf("anchored transcript window = (%d, %d), want (88, 15)", start, visibleHeight)
	}
	model.historyTop = 20
	start, visibleHeight = model.transcriptWindow(100)
	if start != 20 || visibleHeight != 15 {
		t.Fatalf("manual history window = (%d, %d), want (20, 15)", start, visibleHeight)
	}
}

func TestStreamingKeepsResponseViewportAnchored(t *testing.T) {
	text := strings.Repeat("A sentence with enough words to fill several terminal rows.\n\n", 20)
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections(text)}, sessions.State{}, DefaultSpeed))
	model = applyWindowSize(model, 48, 12)
	reading := model.(Model)
	anchor := reading.streamTop
	next, _ := reading.Update(streamTickMsg(reading.streamID))
	reading = next.(Model)
	if reading.streamTop != anchor {
		t.Fatalf("stream viewport moved from %d to %d during a response", anchor, reading.streamTop)
	}
	current := reading.pages[reading.current]
	live := reading.liveTurnRows()
	futureRows := max(0, len(current.lines)-(len(live)-1))
	total := len(reading.historyLines) + len(live)
	if reading.streamTop+reading.transcriptHeight() < total+futureRows {
		t.Fatalf("viewport anchor %d leaves too little room for %d future rows", reading.streamTop, futureRows)
	}
}

func TestReadingPercentUsesTextProgress(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("Short.", "The second section.")}, sessions.State{}, DefaultSpeed))
	update := func(msg tea.Msg) int {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			model = applyWindowSize(model, size.Width, size.Height)
			return model.(Model).readingPercent()
		}
		model, _ = model.Update(msg)
		return model.(Model).readingPercent()
	}
	if got := update(tea.WindowSizeMsg{Width: 80, Height: 20}); got != 0 {
		t.Fatalf("opening progress = %d%%, want 0%%", got)
	}
	if got := update(tea.KeyPressMsg{Code: tea.KeyEnter}); got != 24 {
		t.Fatalf("first section progress = %d%%, want 24%%", got)
	}
	if got := update(tea.WindowSizeMsg{Width: 40, Height: 14}); got != 24 {
		t.Fatalf("resized progress = %d%%, want 24%%", got)
	}
	if got := update(tea.KeyPressMsg{Code: tea.KeyEnter}); got != 100 {
		t.Fatalf("end progress = %d%%, want 100%%", got)
	}
}

func TestFooterShowsCurrentChapterNotSpeed(t *testing.T) {
	book := publication.Contents{Title: "Example", Sections: []publication.Section{
		{Text: "Chapter One\n\nOne word at a time.", Headings: []publication.Heading{{Start: 0, End: len("Chapter One"), Level: 1}}},
		{Text: "Second section."},
	}}
	model := tea.Model(New(book, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	footer := func() string {
		rows := strings.Split(ansi.Strip(model.View().Content), "\n")
		return rows[len(rows)-1]
	}
	if got := footer(); !strings.Contains(got, "Chapter One") || strings.Contains(got, "tok/s") || strings.Contains(got, "lagom") {
		t.Fatalf("footer = %q, want current chapter heading and no speed", got)
	}
	// Speed changes must not leak into the footer.
	model, _ = model.Update(textKey("+++++++++"))
	if got := footer(); !strings.Contains(got, "Chapter One") || ansi.StringWidth(got) > minWidth {
		t.Fatalf("footer after speed change = %q, want Chapter One within %d columns", got, minWidth)
	}
	if got := model.(Model).chapterLabel(); got != "Chapter One" {
		t.Fatalf("chapterLabel = %q, want Chapter One", got)
	}
}

func TestFooterIndentsChapterAndStaysWithinWidth(t *testing.T) {
	long := strings.Repeat("A very long chapter title ", 4)
	model := New(publication.Contents{Title: "Example", Sections: []publication.Section{
		{Text: long + "Body.", Headings: []publication.Heading{{Start: 0, End: len(long), Level: 1}}},
	}}, sessions.State{}, DefaultSpeed)
	model.resize(minWidth, minHeight)
	footer := ansi.Strip(model.footer())
	if !strings.HasPrefix(footer, "  ") {
		t.Fatalf("footer = %q, want two-space indent", footer)
	}
	if ansi.StringWidth(footer) > minWidth {
		t.Fatalf("footer = %q exceeds width %d", footer, minWidth)
	}
	if !strings.Contains(footer, "…") || !strings.HasSuffix(footer, "?") {
		t.Fatalf("footer = %q, want truncated chapter and ? control", footer)
	}
}

func TestProgressBarMarksPositionWithJunction(t *testing.T) {
	for _, step := range []struct {
		width, percent, marker int
	}{
		{10, 0, 0}, {10, 50, 5}, {10, 100, 9}, {10, -5, 0}, {10, 250, 9}, {0, 50, -1},
	} {
		model := Model{width: step.width + 2*paneMargin}
		got := ansi.Strip(model.progressBar(step.percent))
		if step.width == 0 {
			if got != "" {
				t.Fatalf("progressBar(0, %d) = %q, want empty", step.percent, got)
			}
			continue
		}
		runs := []rune(got)
		markerIndex := -1
		for i, r := range runs {
			if r == '┬' || r == '┐' || r == '┌' {
				markerIndex = i
			}
		}
		if len(runs) != step.width || markerIndex != step.marker {
			t.Fatalf("progressBar(%d, %d) = %q, want a junction marker at %d", step.width, step.percent, got, step.marker)
		}
		if strings.Trim(got, "─┬┐┌╶╴") != "" {
			t.Fatalf("progressBar(%d, %d) = %q, want only line characters and the marker", step.width, step.percent, got)
		}
		wantMarker := '┬'
		if markerIndex == 0 {
			wantMarker = '┌'
		} else if markerIndex == step.width-1 {
			wantMarker = '┐'
		}
		if runs[markerIndex] != wantMarker {
			t.Fatalf("progressBar(%d, %d) marker = %q, want %q", step.width, step.percent, string(runs[markerIndex]), string(wantMarker))
		}
		wantBefore := strings.Repeat("─", markerIndex)
		if markerIndex > 0 {
			wantBefore = "╶" + strings.Repeat("─", markerIndex-1)
		}
		if before := string(runs[:markerIndex]); before != wantBefore {
			t.Fatalf("progressBar(%d, %d) = %q, want %q before the marker", step.width, step.percent, got, wantBefore)
		}
		wantAfter := strings.Repeat("─", step.width-markerIndex-1)
		if markerIndex < step.width-1 {
			wantAfter = strings.Repeat("─", step.width-markerIndex-2) + "╴"
		}
		if after := string(runs[markerIndex+1:]); after != wantAfter {
			t.Fatalf("progressBar(%d, %d) = %q, want %q after the marker", step.width, step.percent, got, wantAfter)
		}
	}
}

func TestProgressBarsMarkBookAndChapterPosition(t *testing.T) {
	book := publication.Contents{Title: "Example", Sections: plainSections(
		strings.Repeat("First chapter words. ", 20), strings.Repeat("Second chapter words. ", 20))}
	model := New(book, sessions.State{}, DefaultSpeed)
	model.resize(80, 20)
	model.finishStream()
	rows := strings.Split(ansi.Strip(model.View().Content), "\n")
	marker := func(row string) int {
		for i, r := range []rune(strings.TrimLeft(row, " ")) {
			if r == '┬' || r == '┐' || r == '┌' {
				return i
			}
		}
		return -1
	}
	bookBar, chapterBar := rows[len(rows)-4], rows[len(rows)-2]
	bookMarker, chapterMarker := marker(bookBar), marker(chapterBar)
	if len([]rune(strings.TrimLeft(bookBar, " "))) != model.frameWidth() || len([]rune(strings.TrimLeft(chapterBar, " "))) != model.frameWidth() {
		t.Fatalf("bars should span the frame: book=%q chapter=%q", bookBar, chapterBar)
	}
	if bookMarker <= 0 || bookMarker >= model.frameWidth() {
		t.Fatalf("book marker at %d of %d, want a partial position", bookMarker, model.frameWidth())
	}
	if chapterMarker <= bookMarker || chapterMarker >= model.frameWidth() {
		t.Fatalf("chapter marker at %d, want further along than book marker %d but not at the end", chapterMarker, bookMarker)
	}
}

func TestSpeedOverlayConnectsLabelToVerticalBar(t *testing.T) {
	model := Model{width: 80 + 2*paneMargin, height: 20, speed: DefaultSpeed}
	rows := make([]string, model.height)
	for i := range rows {
		rows[i] = strings.Repeat(" ", model.frameWidth())
	}
	rows[model.height-composerRows] = model.progressBar(50)
	rows = model.overlaySpeed(rows)

	foundLabel := false
	for _, row := range rows[:model.height-composerRows] {
		plain := ansi.Strip(row)
		if ansi.StringWidth(plain) > model.frameWidth() {
			t.Fatalf("speed overlay row exceeds frame width: %q", plain)
		}
		if strings.Contains(plain, "tok/s ┤") {
			foundLabel = true
		} else if !strings.HasSuffix(plain, "│") {
			t.Fatalf("unselected speed row should end in a vertical bar: %q", plain)
		}
	}
	if !foundLabel {
		t.Fatal("selected speed row should connect its label to the vertical bar")
	}
	bookProgress := ansi.Strip(rows[model.height-composerRows])
	if !strings.HasSuffix(bookProgress, "┘") {
		t.Fatalf("book progress should join the slider with ┘, got %q", bookProgress)
	}
}

func TestSpeedOverlayUsesTeeWhenBookProgressIsAtEnd(t *testing.T) {
	if got := speedProgressJunction(10, 100); got != "┤" {
		t.Fatalf("speed junction at completed book progress = %q, want ┤", got)
	}
}

func TestChapterLabelFallsBackToSectionNumber(t *testing.T) {
	model := tea.Model(New(publication.Contents{Title: "Example", Sections: plainSections("One.", "Two.")}, sessions.State{}, DefaultSpeed))
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if got := model.(Model).chapterLabel(); got != "Chapter 1 of 2" {
		t.Fatalf("chapterLabel = %q, want Chapter 1 of 2", got)
	}
}
