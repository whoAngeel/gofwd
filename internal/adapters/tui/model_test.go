package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func sampleTunnels() []forwarding.Tunnel {
	return []forwarding.Tunnel{
		{PortMapping: forwarding.PortMapping{Host: "devvm", Remote: 5432, Local: 5432, Alias: "db"}, Status: forwarding.StatusUp},
		{PortMapping: forwarding.PortMapping{Host: "devvm", Remote: 8080, Local: 8080, Alias: "web"}, Status: forwarding.StatusStale},
		{PortMapping: forwarding.PortMapping{Host: "other", Remote: 3000, Local: 13000}, Status: forwarding.StatusDown},
		{PortMapping: forwarding.PortMapping{Host: "devvm", Remote: 3000, Local: 3000, Alias: "app"}, Status: forwarding.StatusUp},
	}
}

func keyText(s string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func keyCode(c rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: c}
}

// step feeds msg to the model and returns the updated model and its command.
func step(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	nm, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want Model", next)
	}
	return nm, cmd
}

// collect runs cmd and every command batched inside it, returning the messages.
// Only use it on commands that do not wait on timers.
func collect(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, collect(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// actionResult returns the actionMsg produced by cmd, if any.
func actionResult(cmd tea.Cmd) (actionMsg, bool) {
	for _, msg := range collect(cmd) {
		if a, ok := msg.(actionMsg); ok {
			return a, true
		}
	}
	return actionMsg{}, false
}

func loaded(t *testing.T, f *fakes) Model {
	t.Helper()
	m := New(context.Background(), f.deps())
	m.home = "/home/tester"
	m, _ = step(t, m, tunnelsMsg{tunnels: sampleTunnels()})
	return m
}

func resized(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	m, _ = step(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

// plain is the rendered screen without ANSI sequences.
func plain(m Model) string { return ansi.Strip(m.View().Content) }

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m, _ = step(t, m, keyText(string(r)))
	}
	return m
}

func remotePorts(m Model) []string {
	var got []string
	for _, r := range m.table.rows {
		got = append(got, r.Remote.String())
	}
	return got
}

func TestTunnelsMsgPopulatesRows(t *testing.T) {
	m := loaded(t, newFakes())
	if got := len(m.table.rows); got != 4 {
		t.Fatalf("rows = %d, want 4", got)
	}
	up, stale, down := m.counts()
	if up != 2 || stale != 1 || down != 1 {
		t.Errorf("counts = %d/%d/%d, want 2/1/1", up, stale, down)
	}
	v := plain(m)
	for _, want := range []string{"gofwd", "v9.9.9", "● 2 up · ▲ 1 stale · ○ 1 down", "HOST", "ALIAS", "STATUS", "URL", "Ready."} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
}

func TestStatusGlyphsDistinguishStates(t *testing.T) {
	v := plain(loaded(t, newFakes()))
	for _, want := range []string{"● up", "▲ stale", "○ down"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q", want)
		}
	}
	if got := strings.Count(v, "›"); got != 1 {
		t.Errorf("cursor count = %d, want 1", got)
	}
}

func TestURLColumn(t *testing.T) {
	v := plain(loaded(t, newFakes()))
	if !strings.Contains(v, "http://localhost:3000") {
		t.Errorf("HTTP up row should show its URL:\n%s", v)
	}
	if strings.Contains(v, "http://localhost:5432") {
		t.Error("postgres must not be shown as an HTTP URL")
	}
	if !strings.Contains(v, "localhost:5432") {
		t.Error("postgres should show localhost:5432")
	}
}

func TestFilterNarrowsRows(t *testing.T) {
	tests := []struct {
		name  string
		typed string
		want  []string // remote ports of the rows left
	}{
		{name: "by alias", typed: "db", want: []string{"5432"}},
		{name: "by host", typed: "other", want: []string{"3000"}},
		{name: "by remote port", typed: "8080", want: []string{"8080"}},
		{name: "by local port", typed: "13000", want: []string{"3000"}},
		{name: "case insensitive", typed: "DEVVM", want: []string{"5432", "8080", "3000"}},
		{name: "no match", typed: "zzz", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loaded(t, newFakes())
			m, _ = step(t, m, keyText("/"))
			m = typeText(t, m, tt.typed)
			if got := remotePorts(m); !slices.Equal(got, tt.want) {
				t.Errorf("rows = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilterCounterAndGlobalCounts(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("/"))
	if v := plain(m); !strings.Contains(v, "/ Filter forwards…") || !strings.Contains(v, "4/4 forwards") {
		t.Errorf("filter row missing placeholder or counter:\n%s", v)
	}
	m = typeText(t, m, "db")
	v := plain(m)
	if !strings.Contains(v, "1/4 forwards") {
		t.Errorf("want counter 1/4 forwards:\n%s", v)
	}
	if !strings.Contains(v, "● 2 up · ▲ 1 stale · ○ 1 down") {
		t.Error("header counts must ignore the filter")
	}
}

func TestFilterEnterAppliesEscClears(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("/"))
	m = typeText(t, m, "db")

	m, _ = step(t, m, keyCode(tea.KeyEnter))
	if m.filtering || len(m.table.rows) != 1 {
		t.Fatalf("after enter: filtering=%v rows=%d, want false/1", m.filtering, len(m.table.rows))
	}
	if !strings.Contains(plain(m), "1/4 forwards") {
		t.Error("filter row should stay visible after enter")
	}

	m, _ = step(t, m, keyCode(tea.KeyEscape))
	if m.filtering || len(m.table.rows) != 4 || m.filter.Value() != "" {
		t.Errorf("after esc: filtering=%v rows=%d value=%q", m.filtering, len(m.table.rows), m.filter.Value())
	}
	if strings.Contains(plain(m), "/4 forwards") {
		t.Error("filter row should be hidden after clearing")
	}
}

func TestFilterEscWhileTyping(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("/"))
	m = typeText(t, m, "db")
	m, _ = step(t, m, keyCode(tea.KeyEscape))
	if m.filtering || len(m.table.rows) != 4 {
		t.Errorf("filtering=%v rows=%d, want false/4", m.filtering, len(m.table.rows))
	}
}

func TestNoMatchState(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("/"))
	m = typeText(t, m, "zzz")
	v := plain(m)
	for _, want := range []string{"No matching forwards", "Press Esc to clear the filter", "0/4 forwards", "2 up"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "No forwards yet") {
		t.Error("no-match state must not show the empty state")
	}
}

func TestEmptyState(t *testing.T) {
	m := New(context.Background(), newFakes().deps())
	m, _ = step(t, m, tunnelsMsg{})
	v := plain(m)
	for _, want := range []string{"No forwards yet", "gofwd up <host> <port>", "gofwd", "HOST", "URL", "q quit", "Ready."} {
		if !strings.Contains(v, want) {
			t.Errorf("empty view missing %q:\n%s", want, v)
		}
	}
}

func TestActionKeys(t *testing.T) {
	tests := []struct {
		name   string
		keys   []tea.KeyPressMsg
		busy   string
		status string
		check  func(t *testing.T, f *fakes)
	}{
		{
			name: "d stops selected", keys: []tea.KeyPressMsg{keyText("d")},
			busy: "Stopping tunnel…", status: "✓ Tunnel stopped: devvm:5432",
			check: func(t *testing.T, f *fakes) {
				if len(f.down.calls) != 1 || !slices.Equal(f.down.calls[0].targets, []string{"devvm:5432"}) || f.down.calls[0].all {
					t.Errorf("down calls = %+v, want devvm:5432", f.down.calls)
				}
			},
		},
		{
			name: "j then d stops second row", keys: []tea.KeyPressMsg{keyText("j"), keyText("d")},
			busy: "Stopping tunnel…", status: "✓ Tunnel stopped: devvm:8080",
			check: func(t *testing.T, f *fakes) {
				if len(f.down.calls) != 1 || f.down.calls[0].targets[0] != "devvm:8080" {
					t.Errorf("down calls = %+v, want devvm:8080", f.down.calls)
				}
			},
		},
		{
			name: "u starts selected", keys: []tea.KeyPressMsg{keyText("u")},
			busy: "Starting tunnel…", status: "✓ Tunnel started: devvm:5432",
			check: func(t *testing.T, f *fakes) {
				if len(f.up.calls) != 1 || f.up.calls[0].host != "devvm" || !slices.Equal(f.up.calls[0].targets, []string{"5432"}) {
					t.Errorf("up calls = %+v, want devvm [5432]", f.up.calls)
				}
			},
		},
		{
			name: "o opens an up HTTP service", keys: []tea.KeyPressMsg{keyText("j"), keyText("j"), keyText("j"), keyText("o")},
			busy: "Opening browser…", status: "✓ Opened http://localhost:3000",
			check: func(t *testing.T, f *fakes) {
				if !slices.Equal(f.open.urls, []string{"http://localhost:3000"}) {
					t.Errorf("opened %v", f.open.urls)
				}
			},
		},
		{
			name: "r restores", keys: []tea.KeyPressMsg{keyText("r")},
			busy: "Restoring tunnels…", status: "✓ Tunnels restored",
			check: func(t *testing.T, f *fakes) {
				if f.restore.calls != 1 {
					t.Errorf("restore calls = %d, want 1", f.restore.calls)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakes()
			m := loaded(t, f)
			var cmd tea.Cmd
			for _, k := range tt.keys {
				m, cmd = step(t, m, k)
			}
			if m.busy != 1 {
				t.Errorf("busy = %d, want 1", m.busy)
			}
			if v := plain(m); !strings.Contains(v, "⠋ "+tt.busy) {
				t.Errorf("busy status %q not shown:\n%s", tt.busy, v)
			}
			res, found := actionResult(cmd)
			tt.check(t, f)
			if !found || res.err != nil {
				t.Fatalf("action result = %+v (found=%v), want success", res, found)
			}
			m, _ = step(t, m, res)
			if m.busy != 0 || m.statusErr {
				t.Errorf("busy=%d statusErr=%v", m.busy, m.statusErr)
			}
			if v := plain(m); !strings.Contains(v, tt.status) {
				t.Errorf("view missing %q:\n%s", tt.status, v)
			}
		})
	}
}

func TestOpenNonHTTPDoesNotCallOpener(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, cmd := step(t, m, keyText("o")) // devvm:5432, postgres
	if cmd != nil {
		t.Error("o on a non-HTTP service must not start a command")
	}
	if len(f.open.urls) != 0 || m.busy != 0 {
		t.Errorf("opener called (%v) or busy=%d", f.open.urls, m.busy)
	}
	if !m.statusErr || !strings.Contains(plain(m), "✗ Not an HTTP service: devvm:5432") {
		t.Errorf("status = %q (err=%v)", m.status, m.statusErr)
	}
}

func TestOpenStaleDoesNotCallOpener(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText("j")) // devvm:8080, stale
	m, cmd := step(t, m, keyText("o"))
	if cmd != nil || len(f.open.urls) != 0 {
		t.Error("o on a stale tunnel must not open the browser")
	}
	if !strings.Contains(plain(m), "✗ Tunnel is not up: devvm:8080") {
		t.Errorf("status = %q", m.status)
	}
}

func TestStatusTransitions(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	if !strings.Contains(plain(m), "Ready.") {
		t.Error("idle status should be Ready.")
	}

	// busy -> success
	m, cmd := step(t, m, keyText("u"))
	if !strings.Contains(plain(m), "Starting tunnel…") {
		t.Error("busy status missing")
	}
	res, _ := actionResult(cmd)
	m, _ = step(t, m, res)
	if v := plain(m); !strings.Contains(v, "✓ Tunnel started: devvm:5432") || strings.Contains(v, "Starting tunnel…") {
		t.Errorf("success status wrong:\n%s", v)
	}

	// busy -> error
	m, _ = step(t, m, keyText("d"))
	m, _ = step(t, m, actionMsg{err: errors.New("boom")})
	if v := plain(m); !strings.Contains(v, "✗ boom") || strings.Contains(v, "Stopping tunnel…") {
		t.Errorf("error status wrong:\n%s", v)
	}
}

func TestActionKeysIgnoredWhileFiltering(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText("/"))
	for _, k := range []string{"d", "u", "o", "r", "q", "p", "?"} {
		var cmd tea.Cmd
		m, cmd = step(t, m, keyText(k))
		collect(cmd)
	}
	if len(f.down.calls)+len(f.up.calls)+len(f.open.urls)+f.restore.calls != 0 {
		t.Errorf("actions ran while filtering: %+v", f)
	}
	if got := m.filter.Value(); got != "duorqp?" {
		t.Errorf("filter = %q, want duorqp?", got)
	}
	if m.showHelp || m.mode != modeTable {
		t.Error("help/profiles must not toggle while filtering")
	}
}

func TestErrorMessages(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.Msg
		want string
	}{
		{name: "list error", msg: tunnelsMsg{err: errors.New("boom")}, want: "✗ boom"},
		{name: "action error", msg: actionMsg{err: errors.New("kaput")}, want: "✗ kaput"},
		{
			name: "ssh failure points to the log with ~",
			msg:  actionMsg{err: errors.New("starting ssh master for devvm: exit status 255")},
			want: "✗ SSH failed (see ~/.local/state/gofwd/ssh.log)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(context.Background(), newFakes().deps())
			m.home = "/home/tester"
			if _, ok := tt.msg.(actionMsg); ok {
				m.busy = 1
			}
			m, _ = step(t, m, tt.msg)
			if !m.statusErr || !strings.Contains(plain(m), tt.want) {
				t.Errorf("status = %q (err=%v), want view containing %q", m.status, m.statusErr, tt.want)
			}
		})
	}
}

func TestRefreshErrorClearsOnSuccess(t *testing.T) {
	m := New(context.Background(), newFakes().deps())
	m, _ = step(t, m, tunnelsMsg{err: errors.New("boom")})
	m, _ = step(t, m, tunnelsMsg{tunnels: sampleTunnels()})
	if m.statusErr || m.status != "" {
		t.Errorf("status = %q (err=%v), want cleared", m.status, m.statusErr)
	}
}

func TestSelectionStableAcrossRefresh(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("j")) // devvm:8080
	want := forwarding.Key{Host: "devvm", Remote: 8080}

	// Same forwards, different order and statuses.
	next := sampleTunnels()
	slices.Reverse(next)
	next[2].Status = forwarding.StatusUp
	m, _ = step(t, m, tunnelsMsg{tunnels: next})
	if sel, ok := m.table.selected(); !ok || sel.Key() != want {
		t.Errorf("selected = %v (ok=%v), want %v", sel.Key(), ok, want)
	}

	// The selected forward disappears: the cursor is clamped, not lost.
	m, _ = step(t, m, tunnelsMsg{tunnels: next[:1]})
	if sel, ok := m.table.selected(); !ok || sel.Key() != next[0].Key() {
		t.Errorf("after removal selected = %v (ok=%v)", sel.Key(), ok)
	}
}

func TestNavigationClampsAndScrolls(t *testing.T) {
	var many []forwarding.Tunnel
	for i := range 40 {
		many = append(many, forwarding.Tunnel{
			PortMapping: forwarding.PortMapping{Host: "devvm", Remote: forwarding.Port(3000 + i), Local: forwarding.Port(3000 + i)},
			Status:      forwarding.StatusUp,
		})
	}
	m := New(context.Background(), newFakes().deps())
	m = resized(t, m, 80, 24)
	m, _ = step(t, m, tunnelsMsg{tunnels: many})
	for range 60 {
		m, _ = step(t, m, keyText("j"))
	}
	if m.table.cursor != 39 {
		t.Errorf("cursor = %d, want 39", m.table.cursor)
	}
	if v := plain(m); !strings.Contains(v, "3039") || strings.Contains(v, " 3000 ") {
		t.Errorf("viewport should follow the cursor:\n%s", v)
	}
	for range 60 {
		m, _ = step(t, m, keyText("k"))
	}
	if m.table.cursor != 0 || m.table.offset != 0 {
		t.Errorf("cursor/offset = %d/%d, want 0/0", m.table.cursor, m.table.offset)
	}
}

func TestHelpToggle(t *testing.T) {
	m := loaded(t, newFakes())
	if v := plain(m); !strings.Contains(v, "o open browser") || strings.Contains(v, "toggle help") {
		t.Errorf("compact footer wrong:\n%s", v)
	}
	m, _ = step(t, m, keyText("?"))
	v := plain(m)
	for _, want := range []string{"navigate forwards", "start tunnel", "stop tunnel", "open in browser",
		"restore tunnels", "saved profiles", "filter forwards", "toggle help", "quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("expanded help missing %q:\n%s", want, v)
		}
	}
	if lines := strings.Count(m.View().Content, "\n") + 1; lines != m.height {
		t.Errorf("expanded help changed frame height: %d != %d", lines, m.height)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	long := sampleTunnels()
	long = append(long, forwarding.Tunnel{
		PortMapping: forwarding.PortMapping{Host: "a-very-long-host-name.example.internal", Remote: 8443, Local: 18443, Alias: "an-extremely-long-alias-name"},
		Status:      forwarding.StatusUp,
	})

	sizes := [][2]int{{120, 32}, {100, 28}, {80, 24}, {70, 20}}
	scenarios := []struct {
		name  string
		setup func(t *testing.T, m Model) Model
	}{
		{"table", func(_ *testing.T, m Model) Model { return m }},
		{"help", func(t *testing.T, m Model) Model { m, _ = step(t, m, keyText("?")); return m }},
		{"filter", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("/"))
			return typeText(t, m, "dev")
		}},
		{"no match", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("/"))
			return typeText(t, m, "zzz")
		}},
		{"empty", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, tunnelsMsg{})
			return m
		}},
		{"modal", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, profilesMsg{entries: []forwarding.ProfileEntry{
				{Host: "devvm", Name: "app", Ports: []forwarding.Port{3000, 5432, 6379, 8080}},
				{Host: "other", Name: "web", Ports: []forwarding.Port{8080}},
			}})
			return m
		}},
		{"empty modal", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, profilesMsg{})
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
				if sc.name == "table" {
					p := plain(m)
					if !strings.Contains(p, "▲ stale") {
						t.Error("STATUS must never be truncated")
					}
					if sz[0] < 80 && strings.Contains(p, "http://") {
						t.Error("URL column must be hidden below 80 columns")
					}
				}
			})
		}
	}
}

func TestProfilesModal(t *testing.T) {
	f := newFakes()
	f.profiles.entries = []forwarding.ProfileEntry{
		{Host: "devvm", Name: "app", Ports: []forwarding.Port{3000, 5432, 6379, 8080}},
		{Host: "devvm", Name: "web", Ports: []forwarding.Port{8080}},
	}
	m := loaded(t, f)

	m, cmd := step(t, m, keyText("p"))
	for _, msg := range collect(cmd) {
		m, _ = step(t, m, msg)
	}
	if m.mode != modeProfiles || len(m.profiles) != 2 {
		t.Fatalf("mode=%v profiles=%d, want modal with 2", m.mode, len(m.profiles))
	}
	v := plain(m)
	for _, want := range []string{"Saved profiles", "@app", "3000, 5432, 6379, 8080", "enter start profile · esc close", "╭", "╯"} {
		if !strings.Contains(v, want) {
			t.Errorf("modal missing %q:\n%s", want, v)
		}
	}

	// The modal captures keys: table actions do nothing behind it.
	m, cmd = step(t, m, keyText("d"))
	if cmd != nil || len(f.down.calls) != 0 {
		t.Error("d must not reach the table while the modal is open")
	}

	m, _ = step(t, m, keyText("j"))
	m, cmd = step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeTable {
		t.Error("enter should close the modal")
	}
	res, _ := actionResult(cmd)
	if len(f.up.calls) != 1 || f.up.calls[0].host != "devvm" || !slices.Equal(f.up.calls[0].targets, []string{"@web"}) {
		t.Errorf("up calls = %+v, want devvm [@web]", f.up.calls)
	}
	m, _ = step(t, m, res)
	if !strings.Contains(plain(m), "✓ Profile started: @web") {
		t.Errorf("status = %q", m.status)
	}

	for _, k := range []tea.KeyPressMsg{keyCode(tea.KeyEscape), keyText("q")} {
		m.mode = modeProfiles
		var qc tea.Cmd
		m, qc = step(t, m, k)
		if m.mode != modeTable || qc != nil {
			t.Errorf("%v should close the modal without quitting (mode=%v)", k, m.mode)
		}
	}
}

func TestProfilesModalEmpty(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, profilesMsg{})
	v := plain(m)
	for _, want := range []string{"No saved profiles", "gofwd profile save <host> <name> <ports>"} {
		if !strings.Contains(v, want) {
			t.Errorf("empty modal missing %q:\n%s", want, v)
		}
	}
}

func TestQuitKeys(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{name: "q", key: keyText("q")},
		{name: "ctrl+c", key: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loaded(t, newFakes())
			_, cmd := step(t, m, tt.key)
			if cmd == nil {
				t.Fatal("want a quit command")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Errorf("command did not quit")
			}
		})
	}
}

func TestViewUsesAltScreen(t *testing.T) {
	m := loaded(t, newFakes())
	v := m.View()
	if !strings.Contains(v.Content, "devvm") {
		t.Errorf("view does not contain host:\n%s", v.Content)
	}
	if !v.AltScreen {
		t.Error("view should use the alternate screen")
	}
}

func TestTildePath(t *testing.T) {
	tests := []struct{ path, home, want string }{
		{"/home/u/.local/state/gofwd/ssh.log", "/home/u", "~/.local/state/gofwd/ssh.log"},
		{"/home/u", "/home/u", "~"},
		{"/home/user2/x", "/home/u", "/home/user2/x"},
		{"/tmp/ssh.log", "", "/tmp/ssh.log"},
	}
	for _, tt := range tests {
		if got := tildePath(tt.path, tt.home); got != tt.want {
			t.Errorf("tildePath(%q, %q) = %q, want %q", tt.path, tt.home, got, tt.want)
		}
	}
}
