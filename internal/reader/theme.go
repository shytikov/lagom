package reader

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
)

type readerPalette struct {
	accent     lipgloss.Style
	foreground color.Color
	background color.Color
}

// readerHeaderStyle emphasizes book and modal headings.
var readerHeaderStyle = lipgloss.NewStyle().Bold(true)

// readerDimStyle de-emphasizes supporting text.
var readerDimStyle = lipgloss.NewStyle().Faint(true)

// readerReceiptStyle formats transcript receipts and ETA notices.
var readerReceiptStyle = readerDimStyle.Italic(true)

// renderCursor returns the accent block used at the active text position.
func (palette readerPalette) renderCursor() string {
	return palette.accent.Render("█")
}

// renderPrompt returns the accent marker shared by reader and search prompts.
func (palette readerPalette) renderPrompt() string {
	return palette.accent.Render("❯ ")
}

var defaultPalette = readerPalette{
	accent: lipgloss.NewStyle().Foreground(compat.AdaptiveColor{
		Light: lipgloss.Color("#7A1F5C"),
		Dark:  lipgloss.Color("#FFAD75"),
	}),
	foreground: compat.AdaptiveColor{
		Light: lipgloss.Color("#141414"),
		Dark:  lipgloss.Color("#F8F3E8"),
	},
}

var paperPalette = readerPalette{
	accent:     lipgloss.NewStyle().Foreground(lipgloss.Color("#7A1F5C")),
	foreground: lipgloss.Color("#141414"),
	background: lipgloss.Color("#F8F3E8"),
}

func (m Model) palette() readerPalette {
	if m.paperMode {
		return paperPalette
	}
	return defaultPalette
}
