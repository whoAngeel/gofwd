package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	cursorGutter = 2 // cells reserved for the "›" cursor
	colSep       = 2 // cells between columns
	edgePad      = 1 // padding at each end of a line

	minHostWidth  = 3
	minAliasWidth = 3
	minURLWidth   = 8

	// Reference size and terminal size assumed before the first WindowSizeMsg.
	defaultWidth  = 120
	defaultHeight = 32
)

// colWidths holds the cell width of every table column. URL is 0 when hidden.
type colWidths struct {
	Host, Port, Local, Alias, Status, URL int
}

// visibleCols is the number of columns that are shown.
func (c colWidths) visibleCols() int {
	if c.URL > 0 {
		return 6
	}
	return 5
}

// total is the width of the table content, cursor gutter and separators
// included but edge padding excluded.
func (c colWidths) total() int {
	sum := c.Host + c.Port + c.Local + c.Alias + c.Status + c.URL
	return cursorGutter + sum + colSep*(c.visibleCols()-1)
}

// columnWidths picks the column widths for a terminal width. It starts from the
// 120/100/80 presets and, when the line is still too wide, shrinks URL first
// (hiding it when it would drop below minURLWidth), then ALIAS, then HOST.
// STATUS, PORT and LOCAL are never shrunk.
func columnWidths(termWidth int) colWidths {
	var c colWidths
	switch {
	case termWidth >= 120:
		c = colWidths{Host: 14, Port: 8, Local: 8, Alias: 16, Status: 10, URL: 50}
	case termWidth >= 100:
		c = colWidths{Host: 12, Port: 7, Local: 7, Alias: 12, Status: 9, URL: 39}
	case termWidth >= 80:
		c = colWidths{Host: 10, Port: 6, Local: 6, Alias: 10, Status: 8, URL: 26}
	default:
		c = colWidths{Host: 10, Port: 6, Local: 6, Alias: 10, Status: 8, URL: 0}
	}

	avail := termWidth - 2*edgePad
	excess := c.total() - avail
	if excess > 0 && c.URL > 0 {
		if c.URL-excess >= minURLWidth {
			c.URL -= excess
			excess = 0
		} else {
			c.URL = 0 // hidden
			excess = c.total() - avail
		}
	}
	if excess > 0 {
		cut := min(excess, c.Alias-minAliasWidth)
		c.Alias -= cut
		excess -= cut
	}
	if excess > 0 {
		cut := min(excess, c.Host-minHostWidth)
		c.Host -= cut
	}
	return c
}

// fit truncates s to w cells with an ellipsis. Width is measured with ANSI and
// Unicode awareness.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// padRight pads s with plain spaces up to w cells.
func padRight(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + spacesN(d)
	}
	return s
}

func spacesN(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// tableHeight is how many table rows fit for a terminal height, given the
// fixed regions around the table.
func tableHeight(termHeight, filterRows, footerRows int) int {
	const header, colHeader, statusBar = 1, 1, 1
	return max(termHeight-header-filterRows-colHeader-statusBar-footerRows, 1)
}
