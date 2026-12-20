package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// fwdTable is the state of the forwards table: the visible rows, a cursor and
// a scroll offset. Selection is tracked by forward key so it survives
// refreshes that reorder or drop rows.
type fwdTable struct {
	rows   []forwarding.Tunnel
	cursor int
	offset int
	height int // viewport height in rows

	key    forwarding.Key
	hasKey bool
}

// setHeight resizes the viewport and keeps the cursor visible.
func (t *fwdTable) setHeight(h int) {
	t.height = max(h, 1)
	t.ensureVisible()
}

// setRows replaces the rows, moving the cursor to the previously selected
// forward when it is still present, else clamping it.
func (t *fwdTable) setRows(rows []forwarding.Tunnel) {
	t.rows = rows
	found := false
	if t.hasKey {
		for i, r := range rows {
			if r.Key() == t.key {
				t.cursor, found = i, true
				break
			}
		}
	}
	if !found {
		t.cursor = max(min(t.cursor, len(rows)-1), 0)
	}
	t.remember()
	t.ensureVisible()
}

// move shifts the cursor by delta rows, clamped to the table.
func (t *fwdTable) move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.cursor = max(min(t.cursor+delta, len(t.rows)-1), 0)
	t.remember()
	t.ensureVisible()
}

func (t *fwdTable) remember() {
	if t.cursor >= 0 && t.cursor < len(t.rows) {
		t.key, t.hasKey = t.rows[t.cursor].Key(), true
		return
	}
	t.key, t.hasKey = forwarding.Key{}, false
}

func (t *fwdTable) ensureVisible() {
	h := max(t.height, 1)
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+h {
		t.offset = t.cursor - h + 1
	}
	t.offset = max(min(t.offset, len(t.rows)-h), 0)
}

func (t fwdTable) selected() (forwarding.Tunnel, bool) {
	if t.cursor < 0 || t.cursor >= len(t.rows) {
		return forwarding.Tunnel{}, false
	}
	return t.rows[t.cursor], true
}

// visible returns the rows inside the viewport.
func (t fwdTable) visible() []forwarding.Tunnel {
	end := min(t.offset+max(t.height, 1), len(t.rows))
	if t.offset >= end {
		return nil
	}
	return t.rows[t.offset:end]
}

// statusGlyph returns the glyph that distinguishes a status without color.
func statusGlyph(s forwarding.Status) string {
	switch s {
	case forwarding.StatusUp:
		return "●"
	case forwarding.StatusStale:
		return "▲"
	default:
		return "○"
	}
}

// seg is a piece of a table line.
type seg struct {
	text string
	fg   color.Color
}

// composeLine renders segments on one background, then fills up to width.
func composeLine(s styles, bg color.Color, width int, segs []seg) string {
	var b strings.Builder
	used := 0
	for _, sg := range segs {
		b.WriteString(s.on(sg.fg, bg).Render(sg.text))
		used += lipgloss.Width(sg.text)
	}
	if used < width {
		b.WriteString(s.on(s.theme.Text, bg).Render(strings.Repeat(" ", width-used)))
	}
	return b.String()
}

// renderColumnHeader draws the HOST/PORT/... line.
func renderColumnHeader(s styles, c colWidths, width int) string {
	muted := s.theme.Muted
	titles := []struct {
		t string
		w int
	}{
		{"HOST", c.Host}, {"PORT", c.Port}, {"LOCAL", c.Local},
		{"ALIAS", c.Alias}, {"STATUS", c.Status},
	}
	if c.URL > 0 {
		titles = append(titles, struct {
			t string
			w int
		}{"URL", c.URL})
	}
	var b strings.Builder
	b.WriteString(s.spaces(edgePad + cursorGutter))
	for i, ti := range titles {
		if i > 0 {
			b.WriteString(s.spaces(colSep))
		}
		b.WriteString(s.fg(muted).Bold(true).Render(padRight(fit(ti.t, ti.w), ti.w)))
	}
	return s.line(b.String(), width)
}

// renderRow draws one forward. The two gutter cells hold the cursor "›" and
// the mark "◆".
func renderRow(s styles, c colWidths, width int, tn forwarding.Tunnel, selected, marked bool) string {
	th := s.theme
	bg, text := th.Background, th.Text
	if selected {
		bg, text = th.SelectionBackground, th.SelectionText
	}

	alias, aliasFg := string(tn.Alias), text
	if alias == "" {
		alias = "-"
		if !selected {
			aliasFg = th.Muted
		}
	}

	url, urlFg := "-", th.Muted
	if tn.Status == forwarding.StatusUp {
		ep := classify(tn.Remote, tn.Local)
		url = ep.Display
		if ep.HTTP() {
			urlFg = th.Accent
		}
	}
	if selected && url == "-" {
		urlFg = text
	}

	cursor := seg{text: " ", fg: text}
	if selected {
		cursor = seg{text: "›", fg: th.Accent}
	}
	mark := seg{text: " ", fg: text}
	if marked {
		mark = seg{text: "◆", fg: th.Accent}
	}
	sep := seg{text: strings.Repeat(" ", colSep), fg: text}
	cell := func(v string, w int, fg color.Color) seg {
		return seg{text: padRight(fit(v, w), w), fg: fg}
	}

	segs := []seg{
		{text: strings.Repeat(" ", edgePad), fg: text},
		cursor, mark,
		cell(string(tn.Host), c.Host, text), sep,
		cell(tn.Remote.String(), c.Port, text), sep,
		cell(tn.Local.String(), c.Local, text), sep,
		cell(alias, c.Alias, aliasFg), sep,
		cell(statusGlyph(tn.Status)+" "+tn.Status.String(), c.Status, s.statusColor(tn.Status)),
	}
	if c.URL > 0 {
		segs = append(segs, sep, cell(url, c.URL, urlFg))
	}
	return composeLine(s, bg, width, segs)
}
