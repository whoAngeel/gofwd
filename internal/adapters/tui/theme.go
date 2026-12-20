package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme is the single source of truth for every color of the TUI.
type Theme struct {
	Background          color.Color
	Text                color.Color
	Muted               color.Color
	Accent              color.Color
	Up                  color.Color
	Stale               color.Color
	Down                color.Color
	Error               color.Color
	Success             color.Color
	Border              color.Color
	SelectionBackground color.Color
	SelectionText       color.Color
	HeaderBackground    color.Color
}

// DefaultTheme returns the gofwd palette.
func DefaultTheme() Theme {
	return Theme{
		Background:          lipgloss.Color("#101318"),
		Text:                lipgloss.Color("#E4E9F1"),
		Muted:               lipgloss.Color("#A0A9B8"),
		Accent:              lipgloss.Color("#82AAFF"),
		Up:                  lipgloss.Color("#71D6A0"),
		Stale:               lipgloss.Color("#F5C76E"),
		Down:                lipgloss.Color("#A0A9B8"),
		Error:               lipgloss.Color("#FF858B"),
		Success:             lipgloss.Color("#71D6A0"),
		Border:              lipgloss.Color("#404A5B"),
		SelectionBackground: lipgloss.Color("#24364C"),
		SelectionText:       lipgloss.Color("#F5F8FF"),
		HeaderBackground:    lipgloss.Color("#1B222E"),
	}
}

// Dimmed returns the theme with every color pulled towards the background. It
// is used to render the main screen behind a modal.
func (t Theme) Dimmed() Theme {
	const keep = 0.4 // share of the original color that survives
	d := func(c color.Color) color.Color { return blend(c, t.Background, keep) }
	return Theme{
		Background:          t.Background,
		Text:                d(t.Text),
		Muted:               d(t.Muted),
		Accent:              d(t.Accent),
		Up:                  d(t.Up),
		Stale:               d(t.Stale),
		Down:                d(t.Down),
		Error:               d(t.Error),
		Success:             d(t.Success),
		Border:              d(t.Border),
		SelectionBackground: d(t.SelectionBackground),
		SelectionText:       d(t.SelectionText),
		HeaderBackground:    d(t.HeaderBackground),
	}
}

// blend mixes fg over bg; keep is the weight of fg in 0..1.
func blend(fg, bg color.Color, keep float64) color.Color {
	fr, fgc, fb, _ := fg.RGBA()
	br, bgc, bb, _ := bg.RGBA()
	mix := func(a, b uint32) uint8 {
		return uint8((float64(a>>8)*keep + float64(b>>8)*(1-keep)) + 0.5)
	}
	return color.RGBA{R: mix(fr, br), G: mix(fgc, bgc), B: mix(fb, bb), A: 0xff}
}
