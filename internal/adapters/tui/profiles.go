package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const (
	modalMaxWidth  = 78
	modalRefHeight = 13
	modalChrome    = 2 + 5 // border rows + title, blank, column header, blank, footer
)

func (m Model) loadProfilesCmd() tea.Cmd {
	ctx, pl := m.ctx, m.deps.ProfileList
	return func() tea.Msg {
		entries, err := pl.Execute(ctx, "")
		return profilesMsg{entries: entries, err: err}
	}
}

// modalSize returns the outer size of the profiles modal.
func (m Model) modalSize() (w, h int) {
	w = max(min(modalMaxWidth, m.width-4), 24)
	h = max(min(modalRefHeight, m.height-2), modalChrome+1)
	return w, h
}

// modalRows is how many profiles are visible at once.
func (m Model) modalRows() int {
	_, h := m.modalSize()
	return max(h-modalChrome, 1)
}

// handleProfileKey handles keys while the profiles modal is open. The modal
// captures every key.
func (m Model) handleProfileKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case msg.String() == "esc" || msg.String() == "q":
		m.mode = modeTable
	case key.Matches(msg, m.keys.Prev):
		m.profCursor = max(m.profCursor-1, 0)
	case key.Matches(msg, m.keys.Next):
		m.profCursor = max(min(m.profCursor+1, len(m.profiles)-1), 0)
	case msg.String() == "enter":
		if m.profCursor < 0 || m.profCursor >= len(m.profiles) {
			return m, nil
		}
		e := m.profiles[m.profCursor]
		m.mode = modeTable
		cmd := m.runAction(m.upCmd(e.Host, "@"+string(e.Name), true), "Starting profile…")
		return m, cmd
	}
	rows := m.modalRows()
	if m.profCursor < m.profOffset {
		m.profOffset = m.profCursor
	}
	if m.profCursor >= m.profOffset+rows {
		m.profOffset = m.profCursor - rows + 1
	}
	return m, nil
}

func joinPorts(ps []forwarding.Port) string {
	s := make([]string, 0, len(ps))
	for _, p := range ps {
		s = append(s, p.String())
	}
	return strings.Join(s, ", ")
}

// profilesModal renders the centered modal box (rounded border included).
func (m Model) profilesModal() string {
	st := m.st
	th := st.theme
	mw, mh := m.modalSize()
	inner := mw - 2 // inside the border
	listRows := m.modalRows()

	hostW, nameW := 4, 4
	for _, e := range m.profiles {
		hostW = max(hostW, lipgloss.Width(string(e.Host)))
		nameW = max(nameW, lipgloss.Width("@"+string(e.Name)))
	}
	third := max((inner-2*edgePad-cursorGutter-2*colSep)/3, 4)
	hostW, nameW = min(hostW, third), min(nameW, third)
	portsW := max(inner-2*edgePad-cursorGutter-hostW-nameW-2*colSep, 1)

	blank := st.spaces(inner)
	body := []string{
		st.line(st.spaces(edgePad)+st.fg(th.Accent).Bold(true).Render("Saved profiles"), inner),
		blank,
	}

	if len(m.profiles) == 0 {
		empty := st.fg(th.Text).Render("No saved profiles") + "\n\n" +
			st.fg(th.Accent).Render("gofwd profile save <host> <name> <ports>")
		area := lipgloss.Place(inner, listRows+1, lipgloss.Center, lipgloss.Center, empty,
			lipgloss.WithWhitespaceStyle(st.base))
		for _, l := range strings.Split(area, "\n") {
			body = append(body, st.line(l, inner))
		}
	} else {
		hdr := st.fg(th.Muted).Bold(true)
		body = append(body, st.line(
			st.spaces(edgePad+cursorGutter)+
				hdr.Render(padRight("HOST", hostW))+st.spaces(colSep)+
				hdr.Render(padRight("NAME", nameW))+st.spaces(colSep)+
				hdr.Render("PORTS"), inner))
		end := min(m.profOffset+listRows, len(m.profiles))
		shown := 0
		for i := m.profOffset; i < end; i++ {
			e := m.profiles[i]
			bg, text := th.Background, th.Text
			gutter := seg{text: "  ", fg: text}
			if i == m.profCursor {
				bg, text = th.SelectionBackground, th.SelectionText
				gutter = seg{text: "› ", fg: th.Accent}
			}
			cell := func(v string, w int) seg { return seg{text: padRight(fit(v, w), w), fg: text} }
			sep := seg{text: strings.Repeat(" ", colSep), fg: text}
			body = append(body, st.line(composeLine(st, bg, inner, []seg{
				{text: strings.Repeat(" ", edgePad), fg: text}, gutter,
				cell(string(e.Host), hostW), sep,
				cell("@"+string(e.Name), nameW), sep,
				cell(joinPorts(e.Ports), portsW),
			}), inner))
			shown++
		}
		for ; shown < listRows; shown++ {
			body = append(body, blank)
		}
	}

	body = append(body, blank,
		st.line(st.spaces(edgePad)+st.fg(th.Muted).Render("enter start profile · esc close"), inner))
	return st.boxed(body, mw, mh)
}

// boxed frames body (lines of exactly mw-2 cells) in a rounded border, padding
// or cutting it to mh-2 lines.
func (s styles) boxed(body []string, mw, mh int) string {
	inner := mw - 2
	blank := s.spaces(inner)
	for len(body) < mh-2 {
		body = append(body, blank)
	}
	body = body[:max(mh-2, 0)]

	b := lipgloss.RoundedBorder()
	bs := s.fg(s.theme.Border)
	out := make([]string, 0, mh)
	out = append(out, bs.Render(b.TopLeft+strings.Repeat(b.Top, inner)+b.TopRight))
	side := bs.Render(b.Left)
	rside := bs.Render(b.Right)
	for _, l := range body {
		out = append(out, side+l+rside)
	}
	out = append(out, bs.Render(b.BottomLeft+strings.Repeat(b.Bottom, inner)+b.BottomRight))
	return strings.Join(out, "\n")
}
