package reader

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

type readerPalette struct {
	accent     lipgloss.Style
	dim        lipgloss.Style
	header     lipgloss.Style
	foreground color.Color
	background color.Color
}

var paperPalette = readerPalette{
	accent:     lipgloss.NewStyle().Foreground(lipgloss.Color("#8F4A20")),
	dim:        lipgloss.NewStyle().Foreground(lipgloss.Color("#71685D")),
	header:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#29251F")),
	foreground: lipgloss.Color("#29251F"),
	background: lipgloss.Color("#F8F3E8"),
}

func (r Model) palette() readerPalette {
	if r.paperMode {
		return paperPalette
	}
	return readerPalette{
		accent: accent,
		dim:    dim,
		header: header,
	}
}
