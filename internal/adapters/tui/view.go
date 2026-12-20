package tui

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	helpColGap   = 3
	helpMaxCols  = 3
	statusPrefix = edgePad
)

// View renders the screen in the alternate screen buffer.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	var modal string
	switch m.mode {
	case modeProfiles:
		modal = m.profilesModal()
	case modeScanHost:
		modal = m.scanHostModal()
	case modeScanResult:
		modal = m.scanResultModal()
	case modeAlias:
		modal = m.aliasModal()
	case modeForget:
		modal = m.forgetModal()
	case modeSaveProf:
		modal = m.saveProfileModal()
	default:
		return m.finalize(m.renderMain(m.st, false))
	}
	base := m.renderMain(m.dim, true)
	mw, mh := lipgloss.Size(modal)
	x := max((m.width-mw)/2, 0)
	y := max((m.height-mh)/2, 0)
	out := lipgloss.NewCompositor(
		lipgloss.NewLayer(base).Z(0),
		lipgloss.NewLayer(modal).X(x).Y(y).Z(1),
	).Render()
	return m.finalize(out)
}

// finalize forces the frame to exactly width x height cells, painting the
// background wherever the content leaves gaps.
func (m Model) finalize(frame string) string {
	lines := strings.Split(frame, "\n")
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	for i, l := range lines {
		lines[i] = m.st.line(l, m.width)
	}
	return strings.Join(lines, "\n")
}

// renderMain draws the main screen with the given styles. dim is true when
// it is drawn behind the modal (no live widgets).
func (m Model) renderMain(st styles, dim bool) string {
	w := m.width
	lines := []string{m.headerView(st)}
	if m.showFilterRow() {
		lines = append(lines, m.filterView(st, dim))
	}
	lines = append(lines, renderColumnHeader(st, m.cols, w))
	lines = append(lines, m.tableLines(st)...)
	lines = append(lines, m.statusView(st, dim))
	lines = append(lines, m.footerLines(st)...)
	return strings.Join(lines, "\n")
}

func (m Model) headerView(st styles) string {
	th := st.theme
	hb := th.HeaderBackground
	on := func(fg color.Color) lipgloss.Style { return st.on(fg, hb) }

	left := on(th.Accent).Bold(true).Render("gofwd")
	if m.deps.Version != "" {
		left += on(th.Muted).Render(" " + m.deps.Version)
	}

	up, stale, down := m.counts()
	sep := on(th.Border).Render(" · ")
	count := func(glyph string, n int, label string, fg color.Color) string {
		return on(fg).Render(glyph) + on(th.Text).Render(fmt.Sprintf(" %d %s", n, label))
	}
	right := count("●", up, "up", th.Up) + sep +
		count("▲", stale, "stale", th.Stale) + sep +
		count("○", down, "down", th.Down)

	counts := right
	badges := func(watchLabel, markLabel string) string {
		var s string
		if m.watch {
			s += on(th.Accent).Render(watchLabel) + sep
		}
		if n := len(m.marks); n > 0 {
			s += on(th.Accent).Render(fmt.Sprintf(markLabel, n)) + sep
		}
		return s
	}
	right = badges("⟳ auto-restore", "◆ %d marked") + counts

	gap := m.width - 2*edgePad - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		// Too narrow for everything: drop the version, then shorten the
		// badges, then let line() clip.
		left = on(th.Accent).Bold(true).Render("gofwd")
		gap = m.width - 2*edgePad - lipgloss.Width(left) - lipgloss.Width(right)
		if gap < 1 && (m.watch || len(m.marks) > 0) {
			right = badges("⟳", "◆ %d") + counts
			gap = m.width - 2*edgePad - lipgloss.Width(left) - lipgloss.Width(right)
		}
		gap = max(gap, 1)
	}
	pad := func(n int) string { return on(th.Text).Render(strings.Repeat(" ", max(n, 0))) }
	content := pad(edgePad) + left + pad(gap) + right + pad(edgePad)
	if d := m.width - lipgloss.Width(content); d > 0 {
		content += pad(d)
	} else if d < 0 {
		content = ansi.Truncate(content, m.width, "")
	}
	return content
}

func (m Model) filterView(st styles, dim bool) string {
	th := st.theme
	counter := st.fg(th.Muted).Render(m.counterText())

	var input string
	switch {
	case dim && m.filter.Value() == "":
		input = st.fg(th.Muted).Render(filterPlaceholder)
	case dim:
		input = st.fg(th.Accent).Render("/ ") + st.fg(th.Text).Render(m.filter.Value())
	case m.filter.Value() != "":
		input = st.fg(th.Accent).Render("/ ") + m.filter.View()
	default:
		input = m.filter.View()
	}

	room := m.width - 2*edgePad - lipgloss.Width(counter) - 2
	if lipgloss.Width(input) > room {
		input = ansi.Truncate(input, max(room, 0), "")
	}
	gap := max(m.width-2*edgePad-lipgloss.Width(input)-lipgloss.Width(counter), 1)
	line := st.spaces(edgePad) + input + st.spaces(gap) + counter + st.spaces(edgePad)
	return st.line(line, m.width)
}

// tableLines returns exactly table.height lines: the rows, or a centered
// empty state.
func (m Model) tableLines(st styles) []string {
	h := m.table.height
	var out []string
	if len(m.table.rows) == 0 {
		out = strings.Split(m.emptyState(st, h), "\n")
	} else {
		sel, _ := m.table.selected()
		for _, t := range m.table.visible() {
			_, marked := m.marks[t.Key()]
			out = append(out, renderRow(st, m.cols, m.width, t, t.Key() == sel.Key(), marked))
		}
	}
	if len(out) > h {
		out = out[:h]
	}
	for len(out) < h {
		out = append(out, st.spaces(m.width))
	}
	for i, l := range out {
		out[i] = st.line(l, m.width)
	}
	return out
}

func (m Model) emptyState(st styles, h int) string {
	th := st.theme
	var content string
	if len(m.tunnels) == 0 {
		content = st.fg(th.Text).Render("No forwards yet") + "\n\n" +
			st.fg(th.Accent).Render("gofwd up <host> <port>")
	} else {
		content = st.fg(th.Text).Render("No matching forwards") + "\n\n" +
			st.fg(th.Muted).Render("Press Esc to clear the filter")
	}
	return lipgloss.Place(m.width, h, lipgloss.Center, lipgloss.Center, content,
		lipgloss.WithWhitespaceStyle(st.base))
}

// statusView is the one-line status bar.
func (m Model) statusView(st styles, dim bool) string {
	th := st.theme
	avail := max(m.width-2*edgePad, 0)

	var content string
	switch {
	case m.busy > 0:
		spin := m.spin.View()
		if dim {
			spin = st.fg(th.Accent).Render(ansi.Strip(spin))
		}
		text := fit(m.busyText, max(avail-lipgloss.Width(spin)-1, 0))
		content = spin + st.fg(th.Text).Render(" "+text)
	case m.statusErr:
		content = st.fg(th.Error).Render(fit("✗ "+oneLine(m.status), avail))
	case m.statusWarn:
		content = st.fg(th.Stale).Render(fit("▲ "+oneLine(m.status), avail))
	case m.status != "":
		content = st.fg(th.Success).Render(fit("✓ "+oneLine(m.status), avail))
	default:
		content = st.fg(th.Muted).Render(idleStatus)
	}
	return st.line(st.spaces(statusPrefix)+content, m.width)
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// footerLines renders the help footer: one compact line (wrapping when the
// terminal is narrow) or the expanded multi-column help.
func (m Model) footerLines(st styles) []string {
	items := m.keys.helpItems(m.showHelp)
	avail := max(m.width-2*edgePad, 1)
	th := st.theme

	var rows [][]string // each row is a list of already styled cells
	if m.showHelp {
		rows = m.expandedHelp(st, items, avail)
	} else {
		sep := st.fg(th.Border).Render(" · ")
		sepW := lipgloss.Width(sep)
		var cur string
		curW := 0
		for _, it := range items {
			cell := st.fg(th.Accent).Render(it.key) + st.fg(th.Muted).Render(" "+it.desc)
			cw := lipgloss.Width(cell)
			switch {
			case curW == 0:
				cur, curW = cell, cw
			case curW+sepW+cw <= avail:
				cur += sep + cell
				curW += sepW + cw
			default:
				rows = append(rows, []string{cur})
				cur, curW = cell, cw
			}
		}
		if curW > 0 {
			rows = append(rows, []string{cur})
		}
	}

	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, st.line(st.spaces(edgePad)+strings.Join(r, st.spaces(helpColGap)), m.width))
	}
	return out
}

// expandedHelp lays the entries out in up to three columns, column-major.
func (m Model) expandedHelp(st styles, items []helpItem, avail int) [][]string {
	th := st.theme
	keyW, descW := 0, 0
	for _, it := range items {
		keyW = max(keyW, lipgloss.Width(it.key))
		descW = max(descW, lipgloss.Width(it.desc))
	}
	colW := keyW + 2 + descW
	cols := max(min((avail+helpColGap)/(colW+helpColGap), helpMaxCols), 1)
	nrows := (len(items) + cols - 1) / cols

	rows := make([][]string, nrows)
	for i, it := range items {
		r := i % nrows
		cell := st.fg(th.Accent).Render(padRight(it.key, keyW)) +
			st.fg(th.Muted).Render("  "+padRight(fit(it.desc, descW), descW))
		rows[r] = append(rows[r], cell)
	}
	return rows
}
