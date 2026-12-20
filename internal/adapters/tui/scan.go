package tui

import (
	"image/color"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const (
	hostPlaceholder = "Type a host…"

	scanHostFooter   = "enter scan · esc close"
	scanResultFooter = "space select · enter start · a show all · esc close"

	scanCheckW = 4 // "[x] "
	scanPortW  = 6
	scanStateW = 8 // "▲ stale" fits

	// sshPort is hidden from scan results by default: tunneling SSH over SSH
	// is pointless and it is always present.
	sshPort forwarding.Port = 22
)

// scanState is the state of the scan flow: the host picker and the result
// list. The picker has one row per known host plus a final text input row.
type scanState struct {
	hosts      []forwarding.Host
	hostCursor int // len(hosts) is the input row
	hostOffset int
	input      textinput.Model

	host    forwarding.Host
	entries []app.ScanEntry
	showAll bool
	sel     map[forwarding.Port]struct{}
	cursor  int
	offset  int
}

func newScanState(st styles) scanState {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = hostPlaceholder
	in.SetStyles(st.inputStyles())
	return scanState{input: in, sel: make(map[forwarding.Port]struct{})}
}

// focusInput gives the input focus when the cursor is on its row, else takes
// it away.
func (s *scanState) focusInput() tea.Cmd {
	if s.hostCursor >= len(s.hosts) {
		return s.input.Focus()
	}
	s.input.Blur()
	return nil
}

// openScanHosts opens the host picker with the hosts of the current rows and
// of the saved profiles.
func (m *Model) openScanHosts(profiles []forwarding.ProfileEntry) {
	seen := make(map[forwarding.Host]struct{})
	var hosts []forwarding.Host
	add := func(h forwarding.Host) {
		if _, ok := seen[h]; ok || h == "" {
			return
		}
		seen[h] = struct{}{}
		hosts = append(hosts, h)
	}
	for _, t := range m.tunnels {
		add(t.Host)
	}
	for _, p := range profiles {
		add(p.Host)
	}
	slices.Sort(hosts)

	m.scan.hosts = hosts
	m.scan.hostCursor, m.scan.hostOffset = 0, 0
	m.scan.input.Reset()
	m.mode = modeScanHost
}

// openScanResult shows the listeners found on host.
func (m *Model) openScanResult(host forwarding.Host, entries []app.ScanEntry) {
	m.scan.host = host
	m.scan.entries = entries
	m.scan.showAll = false
	m.scan.sel = make(map[forwarding.Port]struct{})
	m.scan.cursor, m.scan.offset = 0, 0
	m.mode = modeScanResult
}

// scanVisible returns the listeners shown: all of them, or all but port 22.
func (m Model) scanVisible() []app.ScanEntry {
	if m.scan.showAll {
		return m.scan.entries
	}
	out := make([]app.ScanEntry, 0, len(m.scan.entries))
	for _, e := range m.scan.entries {
		if e.Listener.Port != sshPort {
			out = append(out, e)
		}
	}
	return out
}

// tunnelFor finds the forward of a remote port on host among the listed rows.
func (m Model) tunnelFor(h forwarding.Host, p forwarding.Port) (forwarding.Tunnel, bool) {
	for _, t := range m.tunnels {
		if t.Host == h && t.Remote == p {
			return t, true
		}
	}
	return forwarding.Tunnel{}, false
}

// scanTargets returns the remote ports Enter would start: the selected rows,
// or the cursor row when none is selected, without the ones already up.
func (m Model) scanTargets() []string {
	vis := m.scanVisible()
	var picked []app.ScanEntry
	for _, e := range vis {
		if _, ok := m.scan.sel[e.Listener.Port]; ok {
			picked = append(picked, e)
		}
	}
	if len(picked) == 0 && m.scan.cursor >= 0 && m.scan.cursor < len(vis) {
		picked = append(picked, vis[m.scan.cursor])
	}
	var targets []string
	for _, e := range picked {
		if t, ok := m.tunnelFor(m.scan.host, e.Listener.Port); ok && t.Status == forwarding.StatusUp {
			continue
		}
		targets = append(targets, e.Listener.Port.String())
	}
	return targets
}

// moveHostCursor shifts the picker cursor and keeps it visible.
func (m *Model) moveHostCursor(delta int) tea.Cmd {
	s := &m.scan
	s.hostCursor = max(min(s.hostCursor+delta, len(s.hosts)), 0)
	rows := m.modalRows()
	if s.hostCursor < s.hostOffset {
		s.hostOffset = s.hostCursor
	}
	if s.hostCursor >= s.hostOffset+rows {
		s.hostOffset = s.hostCursor - rows + 1
	}
	return s.focusInput()
}

func (m *Model) closeScan() {
	m.scan.input.Blur()
	m.mode = modeTable
}

// handleScanHostKey handles keys while the host picker is open. The modal
// captures every key; on the input row letters are text, not navigation.
func (m Model) handleScanHostKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	onInput := m.scan.hostCursor >= len(m.scan.hosts)
	k := msg.String()
	switch {
	case k == "esc":
		m.closeScan()
		return m, nil
	case k == "up" || (!onInput && k == "k"):
		cmd := m.moveHostCursor(-1)
		return m, cmd
	case k == "down" || (!onInput && k == "j"):
		cmd := m.moveHostCursor(1)
		return m, cmd
	case k == "enter":
		var host string
		if onInput {
			host = strings.TrimSpace(m.scan.input.Value())
		} else {
			host = string(m.scan.hosts[m.scan.hostCursor])
		}
		if host == "" {
			return m, nil
		}
		m.closeScan()
		cmd := m.runAction(m.scanCmd(forwarding.Host(host)), "Scanning "+host+"…")
		return m, cmd
	case !onInput:
		if k == "q" {
			m.closeScan()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.scan.input, cmd = m.scan.input.Update(msg)
	return m, cmd
}

// handleScanResultKey handles keys while the scan result is open.
func (m Model) handleScanResultKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	s := &m.scan
	vis := m.scanVisible()
	switch msg.String() {
	case "esc", "q":
		m.mode = modeTable
		return m, nil
	case "up", "k":
		s.cursor = max(s.cursor-1, 0)
	case "down", "j":
		s.cursor = max(min(s.cursor+1, len(vis)-1), 0)
	case "space":
		if s.cursor >= 0 && s.cursor < len(vis) {
			p := vis[s.cursor].Listener.Port
			if _, ok := s.sel[p]; ok {
				delete(s.sel, p)
			} else {
				s.sel[p] = struct{}{}
			}
		}
	case "a":
		s.showAll = !s.showAll
		vis = m.scanVisible()
		s.cursor = max(min(s.cursor, len(vis)-1), 0)
	case "enter":
		targets := m.scanTargets()
		if len(targets) == 0 {
			return m, nil // nothing to start: every chosen port is already up
		}
		m.mode = modeTable
		cmd := m.runAction(m.upManyCmd(s.host, targets), "Starting tunnels…")
		return m, cmd
	}
	rows := m.modalRows()
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+rows {
		s.offset = s.cursor - rows + 1
	}
	s.offset = max(min(s.offset, len(vis)-rows), 0)
	return m, nil
}

// scanHostModal renders the host picker.
func (m Model) scanHostModal() string {
	st := m.st
	th := st.theme
	mw, mh := m.modalSize()
	inner := mw - 2
	listRows := m.modalRows()
	s := m.scan
	blank := st.spaces(inner)
	cellW := max(inner-2*edgePad-cursorGutter, 1)

	body := []string{
		st.line(st.spaces(edgePad)+st.fg(th.Accent).Bold(true).Render("Scan host"), inner),
		blank,
		st.line(st.spaces(edgePad+cursorGutter)+st.fg(th.Muted).Bold(true).Render("HOST"), inner),
	}
	total := len(s.hosts) + 1
	end := min(s.hostOffset+listRows, total)
	shown := 0
	for i := s.hostOffset; i < end; i++ {
		selected := i == s.hostCursor
		if i < len(s.hosts) {
			bg, text := th.Background, th.Text
			gutter := seg{text: "  ", fg: text}
			if selected {
				bg, text = th.SelectionBackground, th.SelectionText
				gutter = seg{text: "› ", fg: th.Accent}
			}
			body = append(body, st.line(composeLine(st, bg, inner, []seg{
				{text: strings.Repeat(" ", edgePad), fg: text}, gutter,
				{text: padRight(fit(string(s.hosts[i]), cellW), cellW), fg: text},
			}), inner))
		} else {
			gutter := st.spaces(cursorGutter)
			if selected {
				gutter = st.fg(th.Accent).Render("› ")
			}
			in := s.input
			in.SetWidth(max(cellW-1, 1))
			body = append(body, st.line(st.spaces(edgePad)+gutter+in.View(), inner))
		}
		shown++
	}
	for ; shown < listRows; shown++ {
		body = append(body, blank)
	}
	body = append(body, blank,
		st.line(st.spaces(edgePad)+st.fg(th.Muted).Render(scanHostFooter), inner))
	return st.boxed(body, mw, mh)
}

// scanRowInfo returns the alias and the state cell of a scanned listener. The
// state comes from the listed forwards, so it follows refreshes while the
// modal is open; it is blank when the port was never mapped.
func (m Model) scanRowInfo(e app.ScanEntry) (alias, state string, stateFg color.Color) {
	th := m.st.theme
	if e.Mapping != nil {
		alias = string(e.Mapping.Alias)
	}
	if t, ok := m.tunnelFor(m.scan.host, e.Listener.Port); ok {
		if alias == "" {
			alias = string(t.Alias)
		}
		return alias, statusGlyph(t.Status) + " " + t.Status.String(), m.st.statusColor(t.Status)
	}
	if e.Mapping != nil {
		return alias, statusGlyph(forwarding.StatusDown) + " down", m.st.statusColor(forwarding.StatusDown)
	}
	return alias, "", th.Text
}

// scanResultModal renders the listeners found by a scan.
func (m Model) scanResultModal() string {
	st := m.st
	th := st.theme
	mw, mh := m.modalSize()
	inner := mw - 2
	listRows := m.modalRows()
	s := m.scan
	vis := m.scanVisible()
	blank := st.spaces(inner)

	avail := max(inner-2*edgePad-cursorGutter-scanCheckW-scanPortW-scanStateW-3*colSep, 2)
	procW := avail / 2
	aliasW := avail - procW

	body := []string{
		st.line(st.spaces(edgePad)+st.fg(th.Accent).Bold(true).Render("Listening on "+string(s.host)), inner),
		blank,
	}

	if len(vis) == 0 {
		empty := st.fg(th.Text).Render("No listening TCP ports") + "\n\n" +
			st.fg(th.Muted).Render("Press a to include port 22")
		area := lipgloss.Place(inner, listRows+1, lipgloss.Center, lipgloss.Center, empty,
			lipgloss.WithWhitespaceStyle(st.base))
		for _, l := range strings.Split(area, "\n") {
			body = append(body, st.line(l, inner))
		}
	} else {
		hdr := st.fg(th.Muted).Bold(true)
		body = append(body, st.line(
			st.spaces(edgePad+cursorGutter+scanCheckW)+
				hdr.Render(padRight("PORT", scanPortW))+st.spaces(colSep)+
				hdr.Render(padRight("PROCESS", procW))+st.spaces(colSep)+
				hdr.Render(padRight("ALIAS", aliasW))+st.spaces(colSep)+
				hdr.Render("STATE"), inner))

		end := min(s.offset+listRows, len(vis))
		shown := 0
		for i := s.offset; i < end; i++ {
			e := vis[i]
			bg, text, muted := th.Background, th.Text, th.Muted
			gutter := seg{text: "  ", fg: text}
			if i == s.cursor {
				bg, text, muted = th.SelectionBackground, th.SelectionText, th.SelectionText
				gutter = seg{text: "› ", fg: th.Accent}
			}
			check := "[ ] "
			if _, ok := s.sel[e.Listener.Port]; ok {
				check = "[x] "
			}
			process, processFg := e.Listener.Process, text
			if process == "" {
				process, processFg = "-", muted
			}
			alias, state, stateFg := m.scanRowInfo(e)
			aliasFg := th.Accent
			if i == s.cursor {
				aliasFg = text
			}
			if alias == "" {
				alias, aliasFg = "-", muted
			}
			cell := func(v string, w int, fg color.Color) seg { return seg{text: padRight(fit(v, w), w), fg: fg} }
			sep := seg{text: strings.Repeat(" ", colSep), fg: text}
			body = append(body, st.line(composeLine(st, bg, inner, []seg{
				{text: strings.Repeat(" ", edgePad), fg: text}, gutter,
				{text: check, fg: text},
				cell(e.Listener.Port.String(), scanPortW, text), sep,
				cell(process, procW, processFg), sep,
				cell(alias, aliasW, aliasFg), sep,
				cell(state, scanStateW, stateFg),
			}), inner))
			shown++
		}
		for ; shown < listRows; shown++ {
			body = append(body, blank)
		}
	}

	body = append(body, blank,
		st.line(st.spaces(edgePad)+st.fg(th.Muted).Render(scanResultFooter), inner))
	return st.boxed(body, mw, mh)
}
