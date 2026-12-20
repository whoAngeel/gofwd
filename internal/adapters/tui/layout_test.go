package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestColumnWidths(t *testing.T) {
	tests := []struct {
		name  string
		width int
		want  colWidths
	}{
		{"120", 120, colWidths{Host: 14, Port: 8, Local: 8, Alias: 16, Status: 10, URL: 50}},
		{"wider than 120", 200, colWidths{Host: 14, Port: 8, Local: 8, Alias: 16, Status: 10, URL: 50}},
		{"119 uses compact", 119, colWidths{Host: 12, Port: 7, Local: 7, Alias: 12, Status: 9, URL: 39}},
		{"100", 100, colWidths{Host: 12, Port: 7, Local: 7, Alias: 12, Status: 9, URL: 39}},
		{"99 uses narrow", 99, colWidths{Host: 10, Port: 6, Local: 6, Alias: 10, Status: 8, URL: 26}},
		{"80", 80, colWidths{Host: 10, Port: 6, Local: 6, Alias: 10, Status: 8, URL: 26}},
		{"70 hides URL", 70, colWidths{Host: 10, Port: 6, Local: 6, Alias: 10, Status: 8, URL: 0}},
		{"50 shrinks ALIAS", 50, colWidths{Host: 10, Port: 6, Local: 6, Alias: 8, Status: 8, URL: 0}},
		{"44 shrinks ALIAS then HOST", 44, colWidths{Host: 9, Port: 6, Local: 6, Alias: 3, Status: 8, URL: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := columnWidths(tt.width); got != tt.want {
				t.Errorf("columnWidths(%d) = %+v, want %+v", tt.width, got, tt.want)
			}
		})
	}
}

func TestColumnWidthsFitAndNeverShrinkFixedColumns(t *testing.T) {
	for w := 44; w <= 220; w++ {
		c := columnWidths(w)
		if got := c.total() + 2*edgePad; got > w {
			t.Fatalf("width %d: layout needs %d cells (%+v)", w, got, c)
		}
		if c.Port < 6 || c.Local < 6 || c.Status < 8 {
			t.Fatalf("width %d: fixed columns shrunk: %+v", w, c)
		}
		if c.Host < minHostWidth || c.Alias < minAliasWidth {
			t.Fatalf("width %d: below minimums: %+v", w, c)
		}
	}
}

func TestFit(t *testing.T) {
	tests := []struct {
		in   string
		w    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"a-very-long-host", 8, "a-very-…"},
		{"日本語のホスト", 6, "日本…"},
		{"x", 0, ""},
	}
	for _, tt := range tests {
		got := fit(tt.in, tt.w)
		if got != tt.want {
			t.Errorf("fit(%q, %d) = %q, want %q", tt.in, tt.w, got, tt.want)
		}
		if lipgloss.Width(got) > tt.w {
			t.Errorf("fit(%q, %d) is %d cells wide", tt.in, tt.w, lipgloss.Width(got))
		}
	}
}

func TestTableHeight(t *testing.T) {
	tests := []struct{ h, filter, footer, want int }{
		{32, 0, 1, 28},
		{32, 1, 1, 27},
		{24, 0, 2, 19},
		{24, 1, 5, 15},
		{3, 1, 5, 1}, // never below one row
	}
	for _, tt := range tests {
		if got := tableHeight(tt.h, tt.filter, tt.footer); got != tt.want {
			t.Errorf("tableHeight(%d,%d,%d) = %d, want %d", tt.h, tt.filter, tt.footer, got, tt.want)
		}
	}
}

func TestRowsRespectColumnWidths(t *testing.T) {
	st := newStyles(DefaultTheme())
	for _, w := range []int{120, 100, 80, 70} {
		c := columnWidths(w)
		for _, tn := range sampleTunnels() {
			for _, sel := range []bool{false, true} {
				for _, marked := range []bool{false, true} {
					line := renderRow(st, c, w, tn, sel, marked)
					if got := lipgloss.Width(line); got != w {
						t.Errorf("width %d selected=%v marked=%v: row is %d cells", w, sel, marked, got)
					}
				}
			}
		}
		if h := renderColumnHeader(st, c, w); lipgloss.Width(h) != w || !strings.Contains(h, "STATUS") {
			t.Errorf("width %d: bad column header", w)
		}
	}
}
