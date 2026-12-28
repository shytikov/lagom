package reader

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

type readerPalette struct {
	accent     lipgloss.Style
	dim        lipgloss.Style
	title      lipgloss.Style
	foreground color.Color
	background color.Color
}

func (r Model) palette() readerPalette {
	if r.paperMode {
		return readerPalette{
			accent:     lipgloss.NewStyle().Foreground(lipgloss.Color("#8F4A20")),
			dim:        lipgloss.NewStyle().Foreground(lipgloss.Color("#71685D")),
			title:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#29251F")),
			foreground: lipgloss.Color("#29251F"),
			background: lipgloss.Color("#F8F3E8"),
		}
	}
	return readerPalette{
		accent: accent,
		dim:    dim,
		title:  title,
	}
}
