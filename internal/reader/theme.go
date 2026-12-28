package reader

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
)

type readerPalette struct {
	accent     lipgloss.Style
	dim        lipgloss.Style
	header     lipgloss.Style
	foreground color.Color
	background color.Color
}

func (palette readerPalette) renderCursor() string {
	return palette.accent.Render("█")
}

var defaultPalette = readerPalette{
	accent: lipgloss.NewStyle().Foreground(
		compat.AdaptiveColor{
			Light: lipgloss.Color("#944820"),
			Dark:  lipgloss.Color("#EAA478"),
		},
	),
	dim:    lipgloss.NewStyle().Faint(true),
	header: lipgloss.NewStyle().Bold(true),
}

var paperPalette = readerPalette{
	accent:     lipgloss.NewStyle().Foreground(lipgloss.Color("#8F4A20")),
	dim:        lipgloss.NewStyle().Foreground(lipgloss.Color("#71685D")),
	header:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#29251F")),
	foreground: lipgloss.Color("#29251F"),
	background: lipgloss.Color("#F8F3E8"),
}

func (m Model) palette() readerPalette {
	if m.paperMode {
		return paperPalette
	}
	return defaultPalette
}
