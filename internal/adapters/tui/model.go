package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const (
	refreshInterval = 3 * time.Second
	watchInterval   = 10 * time.Second
)

const (
	filterPlaceholder = "/ Filter forwards…"
	idleStatus        = "Ready."
	restoringStatus   = "Restoring tunnels…"
)

type mode int

const (
	modeTable mode = iota
	modeProfiles
	modeScanHost   // host picker of the scan flow
	modeScanResult // listeners found by a scan
	modeAlias      // rename-alias dialog
	modeForget     // forget confirmation
	modeSaveProf   // save-profile dialog
	modeHelp
)

// Model is the Bubble Tea model of the TUI.
type Model struct {
	ctx  context.Context
	deps Deps

	keys keyMap
	st   styles // normal theme
	dim  styles // dimmed theme, used behind the modal

	table  fwdTable
	cols   colWidths
	filter textinput.Model
	spin   spinner.Model

	tunnels []forwarding.Tunnel // every active tunnel, as last listed

	mode       mode
	profiles   []forwarding.ProfileEntry
	profCursor int
	profOffset int

	scan scanState

	aliasDlg  aliasDialog
	forgetDlg forgetDialog
	saveDlg   saveDialog
	marks     map[forwarding.Key]struct{} // forwards marked for a profile

	watch      bool          // auto-restore is on
	watchGen   int           // bumped on every toggle; stale tick chains die
	watchEvery time.Duration // time between auto-restore passes
	restoring  bool          // a restore (manual or automatic) is in flight

	filtering  bool // the filter input has focus
	busy       int  // actions in flight
	busyText   string
	spinning   bool // a spinner tick chain is running
	refreshing bool // a List call is in flight
	refreshErr bool // the status line shows a refresh error

	status     string // without the ✓/✗/▲ glyph
	statusErr  bool
	statusWarn bool // shown in the stale color with a ▲ glyph

	home string // for ~ in paths

	width, height int
}

// New builds the TUI model. ctx is passed to every use case call.
func New(ctx context.Context, d Deps) Model {
	theme := DefaultTheme()
	st := newStyles(theme)

	fi := textinput.New()
	fi.Prompt = ""
	fi.Placeholder = filterPlaceholder
	fi.SetStyles(st.inputStyles())

	home, _ := os.UserHomeDir()

	m := Model{
		ctx:        ctx,
		deps:       d,
		keys:       newKeyMap(),
		st:         st,
		dim:        newStyles(theme.Dimmed()),
		filter:     fi,
		spin:       spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(st.fg(theme.Accent))),
		refreshing: true, // Init lists right away
		watch:      d.Watch,
		watchEvery: watchInterval,
		home:       home,
		width:      defaultWidth,
		height:     defaultHeight,
	}
	if m.watch {
		// Init runs one restore right away, before the first tick.
		m.restoring = true
		m.setStatus(restoringStatus)
	}
	m.scan = newScanState(st)
	m.aliasDlg = aliasDialog{input: newPromptInput(st, "alias")}
	m.saveDlg = saveDialog{input: newPromptInput(st, "profile name")}
	m.layout()
	return m
}

// Init lists the tunnels and starts the refresh ticker. When auto-restore
// starts on, it also runs one restore immediately (New marked it in flight)
// and starts the auto-restore ticker.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.listCmd(), tickCmd()}
	if m.watch {
		cmds = append(cmds, m.autoRestoreCmd(), m.watchTickCmd())
	}
	return tea.Batch(cmds...)
}

func tickCmd() tea.Cmd {
	return tea.Tick(refreshInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update handles messages. Use case calls never run here: they are returned
// as commands.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	m.layout()
	return m, cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		if m.refreshing {
			return m, tickCmd()
		}
		m.refreshing = true
		return m, tea.Batch(m.listCmd(), tickCmd())

	case tunnelsMsg:
		m.refreshing = false
		if msg.err != nil {
			m.setError(m.describe(msg.err))
			m.refreshErr = true
			return m, nil
		}
		if m.refreshErr {
			m.status, m.statusErr, m.refreshErr = "", false, false
		}
		m.tunnels = msg.tunnels
		m.pruneMarks()
		m.applyFilter()
		return m, nil

	case watchTickMsg:
		if !m.watch || msg.gen != m.watchGen {
			return m, nil // toggled off, or a stale chain
		}
		next := m.watchTickCmd()
		if m.restoring {
			return m, next
		}
		m.restoring = true
		return m, tea.Batch(m.autoRestoreCmd(), next)

	case autoRestoreMsg:
		m.restoring = false
		text, moved := restoreSummary(msg.results)
		switch {
		case msg.err != nil:
			m.setError(m.describe(msg.err))
		case moved:
			m.setWarning(text)
		case text != "":
			m.setStatus(text)
		}
		if msg.err == nil && text == "" {
			if m.status == restoringStatus {
				m.status = "" // the startup pass found nothing to restore
			}
			return m, nil // nothing was restored: stay silent
		}
		m.refreshErr = false
		if m.refreshing {
			return m, nil
		}
		m.refreshing = true
		return m, m.listCmd()

	case scanHostsMsg:
		if msg.err != nil {
			m.setError(m.describe(msg.err))
		}
		m.openScanHosts(msg.profiles)
		cmd := m.scan.focusInput()
		return m, cmd

	case scanMsg:
		if m.busy > 0 {
			m.busy--
		}
		if msg.err != nil {
			m.setError(m.describe(msg.err))
			return m, nil
		}
		m.openScanResult(msg.host, msg.entries)
		return m, nil

	case actionMsg:
		if m.busy > 0 {
			m.busy--
		}
		if msg.restore {
			m.restoring = false
		}
		if msg.err != nil {
			m.setError(m.describe(msg.err))
		} else {
			m.setStatus(msg.text)
			if msg.clearMarks {
				m.marks = nil
			}
		}
		m.refreshErr = false
		m.refreshing = true
		return m, m.listCmd()

	case profilesMsg:
		if msg.err != nil {
			m.setError(m.describe(msg.err))
			return m, nil
		}
		m.profiles = msg.entries
		m.profCursor, m.profOffset = 0, 0
		m.mode = modeProfiles
		return m, nil

	case spinner.TickMsg:
		if m.busy == 0 {
			m.spinning = false
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	if m.filtering {
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch {
	case m.mode == modeProfiles:
		return m.handleProfileKey(msg)
	case m.mode == modeScanHost:
		return m.handleScanHostKey(msg)
	case m.mode == modeScanResult:
		return m.handleScanResultKey(msg)
	case m.mode == modeAlias:
		return m.handleAliasKey(msg)
	case m.mode == modeForget:
		return m.handleForgetKey(msg)
	case m.mode == modeSaveProf:
		return m.handleSaveProfileKey(msg)
	case m.mode == modeHelp:
		return m.handleHelpKey(msg)
	case m.filtering:
		return m.handleFilterKey(msg)
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case msg.String() == "esc":
		switch {
		case m.filter.Value() != "":
			m.filter.Reset()
			m.applyFilter()
		case len(m.marks) > 0:
			m.marks = nil
		}
	case key.Matches(msg, m.keys.Mark):
		m.toggleMark()
	case key.Matches(msg, m.keys.RenameAlias):
		cmd := m.openAlias()
		return m, cmd
	case key.Matches(msg, m.keys.Forget):
		m.openForget()
	case key.Matches(msg, m.keys.SaveProfile):
		cmd := m.openSaveProfile()
		return m, cmd
	case key.Matches(msg, m.keys.Copy):
		cmd := m.copyURL()
		return m, cmd
	case key.Matches(msg, m.keys.Prev):
		m.table.move(-1)
	case key.Matches(msg, m.keys.Next):
		m.table.move(1)
	case key.Matches(msg, m.keys.Help):
		m.mode = modeHelp
	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
		cmd := m.filter.Focus()
		return m, cmd
	case key.Matches(msg, m.keys.Profiles):
		return m, m.loadProfilesCmd()
	case key.Matches(msg, m.keys.Scan):
		return m, m.loadScanHostsCmd()
	case key.Matches(msg, m.keys.AutoRestore):
		m.watch = !m.watch
		m.watchGen++
		if !m.watch {
			m.setStatus("Auto-restore off")
			return m, nil
		}
		m.setStatus("Auto-restore on")
		if m.restoring {
			return m, m.watchTickCmd()
		}
		m.restoring = true
		return m, tea.Batch(m.autoRestoreCmd(), m.watchTickCmd())
	case key.Matches(msg, m.keys.Restore):
		if m.restoring {
			m.setStatus("Restore already in progress")
			return m, nil
		}
		m.restoring = true
		cmd := m.runAction(m.restoreCmd(), "Restoring tunnels…")
		return m, cmd
	case key.Matches(msg, m.keys.Forward):
		if t, ok := m.table.selected(); ok {
			cmd := m.runAction(m.upCmd(t.Host, t.Remote.String(), false), "Starting tunnel…")
			return m, cmd
		}
	case key.Matches(msg, m.keys.Close):
		if t, ok := m.table.selected(); ok {
			if t.Status == forwarding.StatusDown {
				m.setError("Tunnel is not up: " + t.Key().String())
				return m, nil
			}
			cmd := m.runAction(m.downCmd(t), "Stopping tunnel…")
			return m, cmd
		}
	case key.Matches(msg, m.keys.Open):
		if t, ok := m.table.selected(); ok {
			ep := classify(t.Remote, t.Local)
			switch {
			case !ep.HTTP():
				m.setError("Not an HTTP service: " + t.Key().String())
			case t.Status != forwarding.StatusUp:
				m.setError("Tunnel is not up: " + t.Key().String())
			default:
				cmd := m.runAction(m.openCmd(ep.URL), "Opening browser…")
				return m, cmd
			}
		}
	}
	return m, nil
}

func (m Model) handleFilterKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filter.Reset()
		m.filter.Blur()
		m.filtering = false
		m.applyFilter()
		return m, nil
	case "enter":
		m.filter.Blur()
		m.filtering = false
		return m, nil
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	m.applyFilter()
	return m, cmd
}

// runAction marks an action as in flight and starts the spinner if needed.
func (m *Model) runAction(cmd tea.Cmd, label string) tea.Cmd {
	m.busy++
	m.busyText = label
	if m.spinning {
		return cmd
	}
	m.spinning = true
	return tea.Batch(cmd, m.spin.Tick)
}

func (m *Model) setStatus(s string) {
	m.status, m.statusErr, m.statusWarn = s, false, false
}

func (m *Model) setError(s string) {
	m.status, m.statusErr, m.statusWarn = s, true, false
}

func (m *Model) setWarning(s string) {
	m.status, m.statusErr, m.statusWarn = s, false, true
}

// describe turns an error into a one-line message. ssh failures point to the
// log, since ssh's own stderr never reaches the terminal.
func (m Model) describe(err error) string {
	s := err.Error()
	if m.deps.LogPath != "" && sshAuthFailure(s) {
		return fmt.Sprintf("SSH failed (see %s)", tildePath(m.deps.LogPath, m.home))
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}

// tildePath shows home as "~" at the start of p.
func tildePath(p, home string) string {
	if home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(os.PathSeparator)); ok {
		return "~" + string(os.PathSeparator) + rest
	}
	return p
}

func sshAuthFailure(s string) bool {
	for _, marker := range []string{"starting ssh master", "Permission denied", "Host key verification failed"} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// applyFilter rebuilds the visible rows from the tunnels and the filter. The
// table keeps the selection on the same forward when it is still visible.
func (m *Model) applyFilter() {
	needle := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	view := make([]forwarding.Tunnel, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		if matches(t, needle) {
			view = append(view, t)
		}
	}
	m.table.setRows(view)
}

// matches reports whether needle (lowercase) is a substring of the host, the
// alias, the remote port or the local port.
func matches(t forwarding.Tunnel, needle string) bool {
	if needle == "" {
		return true
	}
	for _, f := range []string{string(t.Host), string(t.Alias), t.Remote.String(), t.Local.String()} {
		if strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

// counts returns how many tunnels are up, stale and down.
func (m Model) counts() (up, stale, down int) {
	for _, t := range m.tunnels {
		switch t.Status {
		case forwarding.StatusUp:
			up++
		case forwarding.StatusStale:
			stale++
		case forwarding.StatusDown:
			down++
		}
	}
	return up, stale, down
}

// showFilterRow reports whether the filter row is on screen.
func (m Model) showFilterRow() bool {
	return m.filtering || m.filter.Value() != ""
}

// layout recomputes everything that depends on the terminal size, the footer
// height and the filter row.
func (m *Model) layout() {
	m.cols = columnWidths(m.width)
	filterRows := 0
	if m.showFilterRow() {
		filterRows = 1
	}
	m.table.setHeight(tableHeight(m.height, filterRows, len(m.footerLines(m.st))))

	prefix := 0
	if m.filter.Value() != "" {
		prefix = 2
	}
	avail := m.width - 2*edgePad - len(m.counterText()) - 2 - prefix
	m.filter.SetWidth(max(avail-1, 8))
}

func (m Model) counterText() string {
	return fmt.Sprintf("%d/%d forwards", len(m.table.rows), len(m.tunnels))
}
