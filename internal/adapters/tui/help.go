package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	helpModalMaxWidth = 100
	helpColGap        = 3
	helpWideInner     = 96
	helpChrome        = 4
	helpFooter        = "? or esc close"
)

// helpItem is one key and what it does.
type helpItem struct{ key, desc string }

// helpGroup is a titled block of the help overlay.
type helpGroup struct {
	title string
	items []helpItem
}

// shortHelp returns the entries of the one-line footer.
func shortHelp() []helpItem {
	return []helpItem{
		{"↑/↓", "navigate"},
		{"u", "up"},
		{"d", "down"},
		{"s", "scan"},
		{"p", "profiles"},
		{"/", "filter"},
		{"?", "more"},
		{"q", "quit"},
	}
}

// helpGroups returns the groups of the help overlay.
func helpGroups() []helpGroup {
	return []helpGroup{
		{"Tunnels", []helpItem{
			{"u", "start tunnel"},
			{"d", "stop tunnel"},
			{"r", "restore all"},
			{"o", "open browser"},
		}},
		{"Edit", []helpItem{
			{"a", "rename alias"},
			{"x", "forget forward"},
			{"y", "copy URL"},
			{"s", "scan host"},
		}},
		{"Profiles", []helpItem{
			{"p", "saved profiles"},
			{"␣", "mark forward"},
			{"P", "save marked"},
		}},
		{"View", []helpItem{
			{"/", "filter forwards"},
			{"w", "toggle auto-restore"},
			{"?", "close help"},
			{"q", "quit"},
		}},
	}
}

// handleHelpKey handles keys while the help overlay is open. It captures
// every key: only closing and quitting do anything.
func (m Model) handleHelpKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help), msg.String() == "esc":
		m.mode = modeTable
	}
	return m, nil
}

// helpBlock renders a group as styled lines (heading first) and returns its
// natural width.
func (m Model) helpBlock(g helpGroup) (lines []string, width int) {
	st := m.st
	th := st.theme
	keyW, descW := 0, 0
	for _, it := range g.items {
		keyW = max(keyW, lipgloss.Width(it.key))
		descW = max(descW, lipgloss.Width(it.desc))
	}
	width = max(keyW+2+descW, lipgloss.Width(g.title))
	lines = append(lines, st.fg(th.Accent).Bold(true).Render(g.title))
	for _, it := range g.items {
		lines = append(lines, st.fg(th.Accent).Render(padRight(it.key, keyW))+
			st.fg(th.Text).Render("  "+it.desc))
	}
	return lines, width
}

// gridColumns returns the width of each of cols grid columns and the total
// width of the grid, for blocks of the given widths laid out row by row.
func gridColumns(widths []int, cols int) (colW []int, total int) {
	colW = make([]int, cols)
	for i, w := range widths {
		colW[i%cols] = max(colW[i%cols], w)
	}
	total = helpColGap * (cols - 1)
	for _, w := range colW {
		total += w
	}
	return colW, total
}

// helpColumns picks how many groups sit side by side: four when the modal is
// wide, else two (a 2x2 grid), else one (stacked).
func helpColumns(widths []int, contentW, inner int) int {
	for _, cols := range []int{4, 2} {
		if cols == 4 && inner < helpWideInner {
			continue
		}
		if _, total := gridColumns(widths, cols); total <= contentW {
			return cols
		}
	}
	return 1
}

// helpModal renders the centered shortcuts overlay.
func (m Model) helpModal() string {
	st := m.st
	th := st.theme
	mw := max(min(m.width-4, helpModalMaxWidth), 24)
	inner := mw - 2
	contentW := max(inner-2*edgePad, 1)
	row := func(content string) string { return st.line(st.spaces(edgePad)+content, inner) }

	groups := helpGroups()
	blocks := make([][]string, len(groups))
	widths := make([]int, len(groups))
	for i, g := range groups {
		blocks[i], widths[i] = m.helpBlock(g)
	}
	cols := helpColumns(widths, contentW, inner)
	colW, _ := gridColumns(widths, cols)

	var body []string
	for start := 0; start < len(blocks); start += cols {
		if start > 0 {
			body = append(body, row(""))
		}
		end := min(start+cols, len(blocks))
		height := 0
		for _, b := range blocks[start:end] {
			height = max(height, len(b))
		}
		for l := range height {
			var cells []string
			for j := start; j < end; j++ {
				cell := ""
				if l < len(blocks[j]) {
					cell = blocks[j][l]
				}
				cells = append(cells, st.line(cell, colW[j-start]))
			}
			body = append(body, row(strings.Join(cells, st.spaces(helpColGap))))
		}
	}

	// Never taller than the terminal: cut the body, keep title and footer.
	mh := min(len(body)+helpChrome+2, max(m.height-2, helpChrome+3))
	body = body[:min(len(body), mh-2-helpChrome)]

	lines := []string{row(st.fg(th.Accent).Bold(true).Render(fit("Keyboard shortcuts", contentW))), row("")}
	lines = append(lines, body...)
	lines = append(lines, row(""), row(st.fg(th.Muted).Render(helpFooter)))
	return st.boxed(lines, mw, mh)
}
