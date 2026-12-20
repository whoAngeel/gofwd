package tui

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// styles builds every lipgloss style from a Theme. It is immutable: a dimmed
// variant is just another styles value built from Theme.Dimmed.
type styles struct {
	theme Theme
	base  lipgloss.Style // Text on Background
}

func newStyles(t Theme) styles {
	return styles{
		theme: t,
		base:  lipgloss.NewStyle().Foreground(t.Text).Background(t.Background),
	}
}

// fg is a style with the given foreground on the screen background.
func (s styles) fg(c color.Color) lipgloss.Style { return s.base.Foreground(c) }

// on is a style with explicit foreground and background.
func (s styles) on(fg, bg color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(fg).Background(bg)
}

// statusColor maps a tunnel status to its semantic color.
func (s styles) statusColor(st forwarding.Status) color.Color {
	switch st {
	case forwarding.StatusUp:
		return s.theme.Up
	case forwarding.StatusStale:
		return s.theme.Stale
	default:
		return s.theme.Down
	}
}

// spaces returns n background-colored cells.
func (s styles) spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return s.base.Render(strings.Repeat(" ", n))
}

// line forces content to exactly w cells: it truncates overflow and pads with
// the background color.
func (s styles) line(content string, w int) string {
	if w <= 0 {
		return ""
	}
	cw := lipgloss.Width(content)
	if cw > w {
		return ansi.Truncate(content, w, "")
	}
	return content + s.spaces(w-cw)
}

// inputStyles themes the filter textinput.
func (s styles) inputStyles() textinput.Styles {
	t := s.theme
	state := textinput.StyleState{
		Text:        s.fg(t.Text),
		Placeholder: s.fg(t.Muted),
		Suggestion:  s.fg(t.Muted),
		Prompt:      s.fg(t.Accent),
	}
	return textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor: textinput.CursorStyle{
			Color: t.Accent,
			Shape: tea.CursorBlock,
			Blink: false,
		},
	}
}
