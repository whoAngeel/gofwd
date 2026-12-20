package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const dialogMaxWidth = 52

// aliasDialog is the state of the rename-alias dialog.
type aliasDialog struct {
	input textinput.Model
	key   forwarding.Key
	err   string
}

// forgetDialog is the state of the forget confirmation.
type forgetDialog struct {
	target forwarding.Tunnel
}

// saveDialog is the state of the save-profile dialog.
type saveDialog struct {
	input textinput.Model
	host  forwarding.Host
	ports []forwarding.Port // sorted
	err   string
}

// newPromptInput builds a themed single-line input for a dialog.
func newPromptInput(st styles, placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = placeholder
	in.SetStyles(st.inputStyles())
	return in
}

// ---- marks ----

func (m *Model) toggleMark() {
	t, ok := m.table.selected()
	if !ok {
		return
	}
	k := t.Key()
	// Copy on write: Model values are copied around by Update.
	next := make(map[forwarding.Key]struct{}, len(m.marks)+1)
	for mk := range m.marks {
		next[mk] = struct{}{}
	}
	if _, on := next[k]; on {
		delete(next, k)
	} else {
		next[k] = struct{}{}
	}
	m.marks = next
}

// pruneMarks drops the marks of forwards that are no longer listed.
func (m *Model) pruneMarks() {
	if len(m.marks) == 0 {
		return
	}
	live := make(map[forwarding.Key]struct{}, len(m.tunnels))
	for _, t := range m.tunnels {
		live[t.Key()] = struct{}{}
	}
	next := make(map[forwarding.Key]struct{}, len(m.marks))
	for k := range m.marks {
		if _, ok := live[k]; ok {
			next[k] = struct{}{}
		}
	}
	m.marks = next
}

// ---- rename alias ----

func (m *Model) openAlias() tea.Cmd {
	t, ok := m.table.selected()
	if !ok {
		return nil
	}
	d := &m.aliasDlg
	d.key, d.err = t.Key(), ""
	d.input.Reset()
	d.input.SetValue(string(t.Alias))
	d.input.CursorEnd()
	m.mode = modeAlias
	return d.input.Focus()
}

func (m Model) handleAliasKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	d := &m.aliasDlg
	switch msg.String() {
	case "esc":
		d.input.Blur()
		m.mode = modeTable
		return m, nil
	case "enter":
		a := forwarding.Alias(strings.TrimSpace(d.input.Value()))
		if err := a.Validate(); err != nil {
			d.err = err.Error()
			return m, nil
		}
		d.input.Blur()
		m.mode = modeTable
		cmd := m.runAction(m.aliasCmd(d.key, a), "Setting alias…")
		return m, cmd
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.err = ""
	return m, cmd
}

func (m Model) aliasCmd(k forwarding.Key, a forwarding.Alias) tea.Cmd {
	ctx, al := m.ctx, m.deps.Alias
	return func() tea.Msg {
		if _, err := al.Execute(ctx, k.String(), a); err != nil {
			return actionMsg{err: err}
		}
		return actionMsg{text: fmt.Sprintf("Alias set: %s → %s", k, a)}
	}
}

// ---- forget ----

func (m *Model) openForget() {
	t, ok := m.table.selected()
	if !ok {
		return
	}
	m.forgetDlg = forgetDialog{target: t}
	m.mode = modeForget
}

func (m Model) handleForgetKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "y":
		t := m.forgetDlg.target
		m.mode = modeTable
		cmd := m.runAction(m.forgetCmd(t.Key(), t.Status != forwarding.StatusDown), "Forgetting…")
		return m, cmd
	case "n", "esc":
		m.mode = modeTable
	}
	return m, nil
}

func (m Model) forgetCmd(k forwarding.Key, force bool) tea.Cmd {
	ctx, fg := m.ctx, m.deps.Forget
	return func() tea.Msg {
		got, err := fg.Execute(ctx, k.String(), force)
		switch {
		case err != nil && got == (forwarding.PortMapping{}):
			return actionMsg{err: err}
		case err != nil:
			// Forgotten, but the ssh master could not be shut down.
			return actionMsg{text: fmt.Sprintf("Forgot %s (%v)", k, err)}
		}
		return actionMsg{text: "Forgot " + k.String()}
	}
}

// ---- copy URL ----

// copyURL puts the selected forward's URL (or localhost:<port> for non-HTTP
// services) on the clipboard.
func (m *Model) copyURL() tea.Cmd {
	t, ok := m.table.selected()
	if !ok {
		return nil
	}
	if t.Status != forwarding.StatusUp {
		m.setError("Tunnel is not up: " + t.Key().String())
		return nil
	}
	text := classify(t.Remote, t.Local).Display
	m.setStatus("Copied " + text)
	return tea.SetClipboard(text)
}

// ---- save profile ----

func (m *Model) openSaveProfile() tea.Cmd {
	var rows []forwarding.Tunnel
	if len(m.marks) > 0 {
		for _, t := range m.tunnels {
			if _, ok := m.marks[t.Key()]; ok {
				rows = append(rows, t)
			}
		}
	} else if t, ok := m.table.selected(); ok {
		rows = append(rows, t)
	}
	if len(rows) == 0 {
		return nil
	}
	host := rows[0].Host
	ports := make([]forwarding.Port, 0, len(rows))
	for _, t := range rows {
		if t.Host != host {
			m.setError("Marked forwards span several hosts")
			return nil
		}
		ports = append(ports, t.Remote)
	}
	slices.Sort(ports)

	d := &m.saveDlg
	d.host, d.ports, d.err = host, ports, ""
	d.input.Reset()
	m.mode = modeSaveProf
	return d.input.Focus()
}

func (m Model) handleSaveProfileKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	d := &m.saveDlg
	switch msg.String() {
	case "esc":
		d.input.Blur()
		m.mode = modeTable
		return m, nil
	case "enter":
		name := forwarding.Profile(strings.TrimSpace(d.input.Value()))
		if err := name.Validate(); err != nil {
			d.err = err.Error()
			return m, nil
		}
		targets := make([]string, 0, len(d.ports))
		for _, p := range d.ports {
			targets = append(targets, p.String())
		}
		d.input.Blur()
		m.mode = modeTable
		cmd := m.runAction(m.saveProfileCmd(d.host, name, targets), "Saving profile…")
		return m, cmd
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.err = ""
	return m, cmd
}

func (m Model) saveProfileCmd(h forwarding.Host, name forwarding.Profile, targets []string) tea.Cmd {
	ctx, ps := m.ctx, m.deps.ProfileSave
	return func() tea.Msg {
		if _, err := ps.Execute(ctx, h, name, targets); err != nil {
			return actionMsg{err: err}
		}
		noun := "ports"
		if len(targets) == 1 {
			noun = "port"
		}
		return actionMsg{
			text:       fmt.Sprintf("Profile saved: @%s (%d %s)", name, len(targets), noun),
			clearMarks: true,
		}
	}
}

// ---- rendering ----

// dialogWidth is the outer width of the small dialogs.
func (m Model) dialogWidth() int {
	return max(min(dialogMaxWidth, m.width-4), 24)
}

// dialog frames a title, body lines and a footer in a rounded box. Body lines
// are already styled; they get the edge padding and are clipped to the box.
func (m Model) dialog(title string, body []string, footer string) string {
	st := m.st
	th := st.theme
	mw := m.dialogWidth()
	inner := mw - 2
	row := func(content string) string { return st.line(st.spaces(edgePad)+content, inner) }

	lines := []string{row(st.fg(th.Accent).Bold(true).Render(fit(title, inner-2*edgePad))), row("")}
	for _, b := range body {
		lines = append(lines, row(b))
	}
	lines = append(lines, row(""), row(st.fg(th.Muted).Render(footer)))
	mh := min(len(lines)+2, max(m.height-2, 3))
	return st.boxed(lines, mw, mh)
}

// dialogInput renders an input sized to the dialog.
func (m Model) dialogInput(in textinput.Model) string {
	in.SetWidth(max(m.dialogWidth()-2-2*edgePad-1, 1))
	return in.View()
}

func (m Model) dialogError(err string) string {
	if err == "" {
		return ""
	}
	return m.st.fg(m.st.theme.Error).Render(fit("✗ "+oneLine(err), m.dialogWidth()-2-2*edgePad))
}

func (m Model) aliasModal() string {
	st := m.st
	d := m.aliasDlg
	return m.dialog("Rename alias", []string{
		st.fg(st.theme.Text).Render(d.key.String()),
		m.dialogInput(d.input),
		m.dialogError(d.err),
	}, "enter save · esc cancel")
}

func (m Model) forgetModal() string {
	st := m.st
	th := st.theme
	t := m.forgetDlg.target
	title := "Forget " + t.Key().String()
	if t.Alias != "" {
		title += " (" + string(t.Alias) + ")"
	}
	title += "?"
	body := []string{st.fg(th.Text).Render("Removes the remembered local port and alias.")}
	if t.Status != forwarding.StatusDown {
		body = append(body, st.fg(th.Stale).Render("The tunnel will be closed."))
	}
	return m.dialog(title, body, "y confirm · n/esc cancel")
}

func (m Model) saveProfileModal() string {
	st := m.st
	th := st.theme
	d := m.saveDlg
	noun := "ports"
	if len(d.ports) == 1 {
		noun = "port"
	}
	return m.dialog("Save profile", []string{
		st.fg(th.Text).Render(string(d.host)) + st.fg(th.Muted).Render(fmt.Sprintf(" · %d %s", len(d.ports), noun)),
		st.fg(th.Muted).Render(fit(joinPorts(d.ports), m.dialogWidth()-2-2*edgePad)),
		m.dialogInput(d.input),
		m.dialogError(d.err),
	}, "enter save · esc cancel")
}
