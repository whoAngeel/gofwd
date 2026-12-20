package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// scanEntries is what the scan fake returns for devvm. Against sampleTunnels,
// 5432 is up, 8080 is stale and 9000 was never mapped.
func scanEntries() []app.ScanEntry {
	pg := forwarding.PortMapping{Host: "devvm", Remote: 5432, Local: 5432, Alias: "db"}
	web := forwarding.PortMapping{Host: "devvm", Remote: 8080, Local: 8080, Alias: "web"}
	return []app.ScanEntry{
		{Listener: forwarding.Listener{Port: 22, Process: "sshd"}},
		{Listener: forwarding.Listener{Port: 5432, Process: "postgres"}, Mapping: &pg},
		{Listener: forwarding.Listener{Port: 8080, Process: "node"}, Mapping: &web},
		{Listener: forwarding.Listener{Port: 9000, Process: "python"}},
	}
}

// feed runs cmd and feeds every message it produces back to the model.
func feed(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for _, msg := range collect(cmd) {
		m, _ = step(t, m, msg)
	}
	return m
}

// openScanPicker presses s and applies the host lookup.
func openScanPicker(t *testing.T, f *fakes) Model {
	t.Helper()
	m := loaded(t, f)
	m, cmd := step(t, m, keyText("s"))
	m = feed(t, m, cmd)
	if m.mode != modeScanHost {
		t.Fatalf("mode = %v, want the host picker", m.mode)
	}
	return m
}

// openScanResult scans devvm from the picker and applies the result.
func openScanResult(t *testing.T, f *fakes) Model {
	t.Helper()
	f.scan.entries = scanEntries()
	m := openScanPicker(t, f)
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	m = feed(t, m, cmd)
	if m.mode != modeScanResult {
		t.Fatalf("mode = %v, want the scan result", m.mode)
	}
	return m
}

func lineWith(t *testing.T, view string, subs ...string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		ok := true
		for _, s := range subs {
			if !strings.Contains(l, s) {
				ok = false
				break
			}
		}
		if ok {
			return l
		}
	}
	t.Fatalf("no line with %q in:\n%s", subs, view)
	return ""
}

func TestScanKeyOpensHostPicker(t *testing.T) {
	f := newFakes()
	f.profiles.entries = []forwarding.ProfileEntry{{Host: "profhost", Name: "app", Ports: []forwarding.Port{80}}}
	m := openScanPicker(t, f)

	if want := []forwarding.Host{"devvm", "other", "profhost"}; !slices.Equal(m.scan.hosts, want) {
		t.Errorf("hosts = %v, want %v", m.scan.hosts, want)
	}
	v := plain(m)
	for _, want := range []string{"Scan host", "HOST", "devvm", "other", "profhost", "Type a host…",
		"enter scan · esc close", "╭", "╯"} {
		if !strings.Contains(v, want) {
			t.Errorf("picker missing %q:\n%s", want, v)
		}
	}

	m, cmd := step(t, m, keyCode(tea.KeyEscape))
	if m.mode != modeTable || cmd != nil {
		t.Errorf("esc: mode=%v cmd=%v, want the table and no command", m.mode, cmd != nil)
	}
}

func TestScanPickerEnterScansHost(t *testing.T) {
	f := newFakes()
	f.scan.entries = scanEntries()
	m := openScanPicker(t, f)
	m, _ = step(t, m, keyText("j")) // devvm -> other
	m, _ = step(t, m, keyText("k")) // back to devvm

	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeTable {
		t.Errorf("mode = %v, want the table while scanning", m.mode)
	}
	if v := plain(m); !strings.Contains(v, "⠋ Scanning devvm…") {
		t.Errorf("busy status missing:\n%s", v)
	}
	m = feed(t, m, cmd)
	if !slices.Equal(f.scan.hosts, []forwarding.Host{"devvm"}) {
		t.Errorf("scanned hosts = %v, want [devvm]", f.scan.hosts)
	}
	if m.mode != modeScanResult || m.busy != 0 {
		t.Errorf("mode=%v busy=%d, want the result and idle", m.mode, m.busy)
	}
	if !strings.Contains(plain(m), "Listening on devvm") {
		t.Errorf("result title missing:\n%s", plain(m))
	}
}

func TestScanPickerTypedHost(t *testing.T) {
	f := newFakes()
	m := openScanPicker(t, f)

	// Enter on an empty input does nothing.
	m, _ = step(t, m, keyCode(tea.KeyDown))
	m, _ = step(t, m, keyCode(tea.KeyDown))
	if m.scan.hostCursor != 2 {
		t.Fatalf("cursor = %d, want the input row (2)", m.scan.hostCursor)
	}
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if cmd != nil || m.mode != modeScanHost {
		t.Fatalf("empty enter: cmd=%v mode=%v, want nothing", cmd != nil, m.mode)
	}

	// j and k are text on the input row.
	m = typeText(t, m, "jk-vm")
	if got := m.scan.input.Value(); got != "jk-vm" {
		t.Fatalf("input = %q, want jk-vm", got)
	}
	m, cmd = step(t, m, keyCode(tea.KeyEnter))
	m = feed(t, m, cmd)
	if !slices.Equal(f.scan.hosts, []forwarding.Host{"jk-vm"}) {
		t.Errorf("scanned hosts = %v, want [jk-vm]", f.scan.hosts)
	}
}

func TestScanErrorShowsSSHLog(t *testing.T) {
	m := loaded(t, newFakes())
	m.busy = 1
	m, _ = step(t, m, scanMsg{host: "devvm", err: errors.New("scan devvm: starting ssh master for devvm: exit status 255")})
	if m.mode != modeTable || m.busy != 0 || !m.statusErr {
		t.Errorf("mode=%v busy=%d statusErr=%v", m.mode, m.busy, m.statusErr)
	}
	if v := plain(m); !strings.Contains(v, "✗ SSH failed (see ~/.local/state/gofwd/ssh.log)") {
		t.Errorf("status wrong:\n%s", v)
	}
}

func TestScanResultHidesSSHPortUntilToggled(t *testing.T) {
	m := openScanResult(t, newFakes())
	v := plain(m)
	for _, want := range []string{"Listening on devvm", "PORT", "PROCESS", "ALIAS", "STATE", "postgres", "node", "python",
		"space select · enter start · a show all · esc close", "[ ] "} {
		if !strings.Contains(v, want) {
			t.Errorf("result missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "sshd") {
		t.Errorf("port 22 must be hidden by default:\n%s", v)
	}
	if l := modalPart(lineWith(t, v, "postgres")); !strings.Contains(l, "db") || !strings.Contains(l, "● up") {
		t.Errorf("postgres row = %q, want alias db and ● up", l)
	}
	if l := modalPart(lineWith(t, v, "node")); !strings.Contains(l, "web") || !strings.Contains(l, "▲ stale") {
		t.Errorf("node row = %q, want alias web and ▲ stale", l)
	}
	if l := modalPart(lineWith(t, v, "python")); strings.Contains(l, "●") || strings.Contains(l, "○") || strings.Contains(l, "▲") {
		t.Errorf("unmapped row = %q, want a blank state", l)
	}

	m, _ = step(t, m, keyText("a"))
	if !strings.Contains(plain(m), "sshd") {
		t.Errorf("a should show port 22:\n%s", plain(m))
	}
	m, _ = step(t, m, keyText("a"))
	if strings.Contains(plain(m), "sshd") {
		t.Error("a again should hide port 22")
	}

	m, cmd := step(t, m, keyCode(tea.KeyEscape))
	if m.mode != modeTable || cmd != nil {
		t.Errorf("esc: mode=%v cmd=%v", m.mode, cmd != nil)
	}
}

func TestScanResultStartsSelectedSkippingUp(t *testing.T) {
	f := newFakes()
	m := openScanResult(t, f)

	m, _ = step(t, m, keyText(" ")) // 5432, already up
	m, _ = step(t, m, keyText("j"))
	m, _ = step(t, m, keyText(" ")) // 8080
	m, _ = step(t, m, keyText("j"))
	m, _ = step(t, m, keyText(" ")) // 9000
	if len(m.scan.sel) != 3 {
		t.Fatalf("selected = %d, want 3", len(m.scan.sel))
	}
	if got := strings.Count(plain(m), "[x] "); got != 3 {
		t.Errorf("checked rows = %d, want 3", got)
	}
	m, _ = step(t, m, keyText(" ")) // unselect 9000
	m, _ = step(t, m, keyText(" ")) // and select it again

	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeTable {
		t.Errorf("mode = %v, want the table", m.mode)
	}
	res, found := actionResult(cmd)
	if !found || res.err != nil {
		t.Fatalf("action result = %+v (found=%v)", res, found)
	}
	if len(f.up.calls) != 1 || f.up.calls[0].host != "devvm" || !slices.Equal(f.up.calls[0].targets, []string{"8080", "9000"}) {
		t.Fatalf("up calls = %+v, want one call devvm [8080 9000]", f.up.calls)
	}
	m, _ = step(t, m, res)
	if v := plain(m); !strings.Contains(v, "✓ Tunnels started: devvm:8080, devvm:9000") {
		t.Errorf("status wrong:\n%s", v)
	}
}

func TestScanResultEnterUsesCursorRow(t *testing.T) {
	t.Run("up row is ignored", func(t *testing.T) {
		f := newFakes()
		m := openScanResult(t, f) // cursor on 5432, which is up
		m, cmd := step(t, m, keyCode(tea.KeyEnter))
		if cmd != nil || len(f.up.calls) != 0 || m.mode != modeScanResult {
			t.Errorf("cmd=%v up=%v mode=%v, want a no-op", cmd != nil, f.up.calls, m.mode)
		}
	})
	t.Run("stale row starts", func(t *testing.T) {
		f := newFakes()
		m := openScanResult(t, f)
		m, _ = step(t, m, keyText("j")) // 8080, stale
		m, cmd := step(t, m, keyCode(tea.KeyEnter))
		res, _ := actionResult(cmd)
		if len(f.up.calls) != 1 || !slices.Equal(f.up.calls[0].targets, []string{"8080"}) {
			t.Fatalf("up calls = %+v, want [8080]", f.up.calls)
		}
		m, _ = step(t, m, res)
		if !strings.Contains(plain(m), "✓ Tunnel started: devvm:8080") {
			t.Errorf("status = %q", m.status)
		}
	})
}

func TestScanResultUpErrors(t *testing.T) {
	tests := []struct {
		name        string
		keepResults bool
		want        string
	}{
		{name: "partial", keepResults: true, want: "✗ started devvm:8080, devvm:9000; boom"},
		{name: "total", want: "✗ up devvm:8080, devvm:9000: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakes()
			m := openScanResult(t, f)
			f.up.err = errors.New("boom")
			f.up.keepResults = tt.keepResults
			m, _ = step(t, m, keyText("j")) // 8080
			m, _ = step(t, m, keyText(" "))
			m, _ = step(t, m, keyText("j")) // 9000
			m, _ = step(t, m, keyText(" "))
			m, cmd := step(t, m, keyCode(tea.KeyEnter))
			res, found := actionResult(cmd)
			if !found || res.err == nil {
				t.Fatalf("action result = %+v (found=%v), want an error", res, found)
			}
			m, _ = step(t, m, res)
			if v := plain(m); !strings.Contains(v, tt.want) {
				t.Errorf("view missing %q:\n%s", tt.want, v)
			}
		})
	}
}

// modalPart is the text between the first and last vertical border of a line,
// which leaves out whatever the main screen shows beside the modal.
func modalPart(l string) string {
	i, j := strings.Index(l, "│"), strings.LastIndex(l, "│")
	if i < 0 || j <= i {
		return l
	}
	return l[i : j+len("│")]
}

func TestScanResultEmpty(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, scanMsg{host: "devvm", entries: []app.ScanEntry{
		{Listener: forwarding.Listener{Port: 22, Process: "sshd"}},
	}})
	v := plain(m)
	for _, want := range []string{"Listening on devvm", "No listening TCP ports", "Press a to include port 22"} {
		if !strings.Contains(v, want) {
			t.Errorf("empty result missing %q:\n%s", want, v)
		}
	}
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if cmd != nil {
		t.Error("enter on an empty result must do nothing")
	}
	m, _ = step(t, m, keyText("a"))
	if !strings.Contains(plain(m), "sshd") {
		t.Error("a should reveal port 22")
	}
}

func TestAutoRestoreToggleAndHeader(t *testing.T) {
	m := loaded(t, newFakes())
	if m.watch || strings.Contains(plain(m), "⟳") {
		t.Fatal("auto-restore must start off")
	}

	m, cmd := step(t, m, keyText("w"))
	if !m.watch || cmd == nil {
		t.Errorf("watch=%v cmd=%v, want on with a tick", m.watch, cmd != nil)
	}
	v := plain(m)
	for _, want := range []string{"⟳ auto-restore", "● 2 up · ▲ 1 stale · ○ 1 down", "✓ Auto-restore on"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}

	m, cmd = step(t, m, keyText("w"))
	if m.watch || cmd != nil {
		t.Errorf("watch=%v cmd=%v, want off and no command", m.watch, cmd != nil)
	}
	v = plain(m)
	if strings.Contains(v, "⟳") || !strings.Contains(v, "✓ Auto-restore off") {
		t.Errorf("indicator should be gone:\n%s", v)
	}
}

func TestAutoRestoreStartsOnWithDeps(t *testing.T) {
	f := newFakes()
	d := f.deps()
	d.Watch = true
	m := New(context.Background(), d)
	if !m.watch || !strings.Contains(plain(m), "⟳ auto-restore") {
		t.Errorf("watch=%v, want on with the indicator", m.watch)
	}
}

func TestAutoRestoreTick(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m.watchEvery = time.Millisecond

	// Off: the tick is dropped.
	_, cmd := step(t, m, watchTickMsg{gen: m.watchGen})
	if cmd != nil || f.restore.calls != 0 {
		t.Fatalf("off: cmd=%v restores=%d, want nothing", cmd != nil, f.restore.calls)
	}

	m, _ = step(t, m, keyText("w"))

	// A tick of an older toggle is dropped.
	_, cmd = step(t, m, watchTickMsg{gen: m.watchGen - 1})
	if cmd != nil || f.restore.calls != 0 {
		t.Fatalf("stale chain: cmd=%v restores=%d, want nothing", cmd != nil, f.restore.calls)
	}

	// In flight: no restore, but the chain goes on.
	busy := m
	busy.restoring = true
	_, cmd = step(t, busy, watchTickMsg{gen: busy.watchGen})
	msgs := collect(cmd)
	if f.restore.calls != 0 {
		t.Errorf("in flight: restores = %d, want 0", f.restore.calls)
	}
	if len(msgs) != 1 {
		t.Fatalf("in flight: %d messages, want only the next tick", len(msgs))
	}
	if _, ok := msgs[0].(watchTickMsg); !ok {
		t.Errorf("in flight: message = %T, want watchTickMsg", msgs[0])
	}

	// Turning watch on starts an immediate restore, so the model is busy.
	if !m.restoring {
		t.Fatal("w on: restoring flag not set")
	}

	// On and idle: one restore, then the next tick.
	idle := m
	idle.restoring = false
	next, cmd := step(t, idle, watchTickMsg{gen: idle.watchGen})
	if !next.restoring {
		t.Error("restoring flag not set")
	}
	msgs = collect(cmd)
	if f.restore.calls != 1 {
		t.Fatalf("restores = %d, want 1", f.restore.calls)
	}
	var sawResult, sawTick bool
	for _, msg := range msgs {
		switch msg.(type) {
		case autoRestoreMsg:
			sawResult = true
			next, _ = step(t, next, msg)
		case watchTickMsg:
			sawTick = true
		}
	}
	if !sawResult || !sawTick {
		t.Errorf("messages = %v, want a restore result and the next tick", msgs)
	}
	if next.restoring {
		t.Error("restoring flag not cleared by the result")
	}
}

func TestManualRestoreMarksInFlight(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, cmd := step(t, m, keyText("r"))
	if !m.restoring {
		t.Fatal("r should mark a restore in flight")
	}
	m, cmd2 := step(t, m, keyText("r"))
	if cmd2 != nil {
		t.Error("a second r must not start another restore")
	}
	res, _ := actionResult(cmd)
	m, _ = step(t, m, res)
	if m.restoring {
		t.Error("the restore result should clear the flag")
	}
}

func TestAutoRestoreResults(t *testing.T) {
	res := func(port forwarding.Port, restored, reassigned bool) app.RestoreResult {
		r := app.RestoreResult{
			Mapping:  forwarding.PortMapping{Host: "devvm", Remote: port, Local: port},
			Restored: restored,
		}
		if reassigned {
			r.Reassigned = true
			r.PreviousLocal = port
			r.Mapping.Local = port + 10000
		}
		return r
	}
	tests := []struct {
		name    string
		msg     autoRestoreMsg
		want    string // substring of the screen; empty means silent
		warn    bool
		isError bool
	}{
		{name: "one restored", msg: autoRestoreMsg{results: []app.RestoreResult{res(8080, true, false)}},
			want: "✓ Restored devvm:8080"},
		{name: "several restored", msg: autoRestoreMsg{results: []app.RestoreResult{
			res(8080, true, false), res(9090, true, false), res(5432, true, false)}},
			want: "✓ Restored 3 tunnels"},
		{name: "reassigned", msg: autoRestoreMsg{results: []app.RestoreResult{res(8080, true, true)}},
			want: "▲ devvm:8080 moved to local 18080", warn: true},
		{name: "healthy", msg: autoRestoreMsg{results: []app.RestoreResult{res(8080, false, false)}}},
		{name: "nothing", msg: autoRestoreMsg{}},
		{name: "error", msg: autoRestoreMsg{err: errors.New("auto-restore: boom")}, want: "✗ auto-restore: boom", isError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakes()
			m := loaded(t, f)
			m.restoring = true
			m, cmd := step(t, m, tt.msg)
			if m.restoring {
				t.Error("restoring flag not cleared")
			}
			if tt.want == "" {
				if cmd != nil || m.status != "" {
					t.Errorf("want silence, got status %q cmd=%v", m.status, cmd != nil)
				}
				return
			}
			if v := plain(m); !strings.Contains(v, tt.want) {
				t.Errorf("view missing %q:\n%s", tt.want, v)
			}
			if m.statusWarn != tt.warn || m.statusErr != tt.isError {
				t.Errorf("warn=%v err=%v, want %v/%v", m.statusWarn, m.statusErr, tt.warn, tt.isError)
			}
			// Anything that changed refreshes the list.
			collect(cmd)
			if f.list.calls != 1 {
				t.Errorf("list calls = %d, want 1", f.list.calls)
			}
		})
	}
}

func TestDownRows(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	if v := plain(m); !strings.Contains(v, "○ down") {
		t.Errorf("down row missing its ○ glyph:\n%s", v)
	}
	m, _ = step(t, m, keyText("j"))
	m, _ = step(t, m, keyText("j")) // other:3000, down

	m, cmd := step(t, m, keyText("d"))
	if cmd != nil || len(f.down.calls) != 0 {
		t.Errorf("d on a down row must not call Down (cmd=%v calls=%v)", cmd != nil, f.down.calls)
	}
	if v := plain(m); !strings.Contains(v, "✗ Tunnel is not up: other:3000") {
		t.Errorf("status wrong:\n%s", v)
	}

	m, cmd = step(t, m, keyText("u"))
	res, _ := actionResult(cmd)
	if len(f.up.calls) != 1 || f.up.calls[0].host != "other" || !slices.Equal(f.up.calls[0].targets, []string{"3000"}) {
		t.Fatalf("up calls = %+v, want other [3000]", f.up.calls)
	}
	m, _ = step(t, m, res)
	if !strings.Contains(plain(m), "✓ Tunnel started: other:3000") {
		t.Errorf("status = %q", m.status)
	}
}

func TestListCmdIncludesStoppedForwards(t *testing.T) {
	f := newFakes()
	m := New(context.Background(), f.deps())
	if _, ok := m.listCmd()().(tunnelsMsg); !ok || !f.list.lastAll {
		t.Errorf("listCmd must ask for all forwards (lastAll=%v)", f.list.lastAll)
	}
}

func TestDepsValidateRequiresScan(t *testing.T) {
	d := newFakes().deps()
	d.Scan = nil
	if err := d.validate(); err == nil {
		t.Error("validate should reject a missing Scan")
	}
}

func TestHelpMentionsScanAndAutoRestore(t *testing.T) {
	m := loaded(t, newFakes())
	v := plain(m)
	for _, want := range []string{"s scan", "p profiles"} {
		if !strings.Contains(v, want) {
			t.Errorf("short footer missing %q:\n%s", want, v)
		}
	}
	m, _ = step(t, m, keyText("?"))
	v = plain(m)
	for _, want := range []string{"scan host", "toggle auto-restore"} {
		if !strings.Contains(v, want) {
			t.Errorf("help overlay missing %q:\n%s", want, v)
		}
	}
}

func TestViewFitsTerminalWithScanAndWatch(t *testing.T) {
	long := append(sampleTunnels(), forwarding.Tunnel{
		PortMapping: forwarding.PortMapping{Host: "a-very-long-host-name.example.internal", Remote: 8443, Local: 18443, Alias: "an-extremely-long-alias-name"},
		Status:      forwarding.StatusUp,
	})
	manyEntries := scanEntries()
	for i := range 30 {
		manyEntries = append(manyEntries, app.ScanEntry{Listener: forwarding.Listener{
			Port: forwarding.Port(3000 + i), Process: "a-very-long-process-name-here"}})
	}

	sizes := [][2]int{{120, 32}, {100, 28}, {80, 24}, {70, 20}}
	scenarios := []struct {
		name  string
		setup func(t *testing.T, m Model) Model
	}{
		{"watch", func(t *testing.T, m Model) Model { m, _ = step(t, m, keyText("w")); return m }},
		{"watch warning", func(t *testing.T, m Model) Model {
			m.watch = true
			m, _ = step(t, m, autoRestoreMsg{results: []app.RestoreResult{{
				Mapping:  forwarding.PortMapping{Host: "a-very-long-host-name.example.internal", Remote: 8443, Local: 28443},
				Restored: true, Reassigned: true, PreviousLocal: 18443}}})
			return m
		}},
		{"picker", func(t *testing.T, m Model) Model { m, _ = step(t, m, scanHostsMsg{}); return m }},
		{"picker input", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, scanHostsMsg{})
			for range 10 {
				m, _ = step(t, m, keyCode(tea.KeyDown))
			}
			return typeText(t, m, "a-host-typed-by-the-user.example.internal")
		}},
		{"picker with watch", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("w"))
			m, _ = step(t, m, scanHostsMsg{})
			return m
		}},
		{"result", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, scanMsg{host: "devvm", entries: scanEntries()})
			m, _ = step(t, m, keyText("a"))
			return m
		}},
		{"result scrolled", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, scanMsg{host: "devvm", entries: manyEntries})
			for range 20 {
				m, _ = step(t, m, keyText("j"))
				m, _ = step(t, m, keyText(" "))
			}
			return m
		}},
		{"result empty", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, scanMsg{host: "devvm"})
			return m
		}},
	}
	for _, sz := range sizes {
		for _, sc := range scenarios {
			t.Run(sc.name+"/"+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
				m := New(context.Background(), newFakes().deps())
				m = resized(t, m, sz[0], sz[1])
				m, _ = step(t, m, tunnelsMsg{tunnels: long})
				m = sc.setup(t, m)
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) != sz[1] {
					t.Errorf("lines = %d, want %d", len(lines), sz[1])
				}
				for i, l := range lines {
					if w := lipgloss.Width(l); w != sz[0] {
						t.Errorf("line %d width = %d, want %d: %q", i, w, sz[0], ansi.Strip(l))
					}
				}
			})
		}
	}
}
