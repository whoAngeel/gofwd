package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// sampleTunnels rows: 0 devvm:5432 up (db), 1 devvm:8080 stale (web),
// 2 other:3000 down, 3 devvm:3000 up (app).

func moveDown(t *testing.T, m Model, n int) Model {
	t.Helper()
	for range n {
		m, _ = step(t, m, keyText("j"))
	}
	return m
}

func TestAliasModal(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m = moveDown(t, m, 1) // devvm:8080 (web)

	m, _ = step(t, m, keyText("a"))
	if m.mode != modeAlias || m.aliasDlg.input.Value() != "web" {
		t.Fatalf("mode=%v value=%q, want the alias modal prefilled with web", m.mode, m.aliasDlg.input.Value())
	}
	v := plain(m)
	for _, want := range []string{"Rename alias", "devvm:8080", "web", "enter save · esc cancel", "╭"} {
		if !strings.Contains(v, want) {
			t.Errorf("modal missing %q:\n%s", want, v)
		}
	}

	// Table keys do not leak through the modal.
	m, cmd := step(t, m, keyText("d"))
	if cmd != nil && len(f.down.calls) != 0 {
		t.Error("d must not reach the table")
	}
	if got := m.aliasDlg.input.Value(); got != "webd" {
		t.Fatalf("value = %q, want webd (typed into the input)", got)
	}

	// Invalid alias: inline error, modal stays, no call.
	m, _ = step(t, m, keyText("!"))
	m, cmd = step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeAlias || cmd != nil || len(f.alias.calls) != 0 {
		t.Fatalf("invalid: mode=%v cmd=%v calls=%v, want the modal open and no call", m.mode, cmd != nil, f.alias.calls)
	}
	if v := plain(m); !strings.Contains(v, "✗ alias") {
		t.Errorf("inline error missing:\n%s", v)
	}

	// Fix it and save.
	m, _ = step(t, m, keyCode(tea.KeyBackspace)) // drops "!"
	m, _ = step(t, m, keyCode(tea.KeyBackspace)) // drops "d"
	m = typeText(t, m, "2")
	m, cmd = step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeTable {
		t.Errorf("mode = %v, want the table", m.mode)
	}
	res, found := actionResult(cmd)
	if !found || res.err != nil {
		t.Fatalf("action result = %+v (found=%v)", res, found)
	}
	if len(f.alias.calls) != 1 || f.alias.calls[0] != (aliasCall{target: "devvm:8080", alias: "web2"}) {
		t.Fatalf("alias calls = %+v, want devvm:8080 web2", f.alias.calls)
	}
	m, cmd = step(t, m, res)
	if v := plain(m); !strings.Contains(v, "✓ Alias set: devvm:8080 → web2") {
		t.Errorf("status wrong:\n%s", v)
	}
	if cmd == nil {
		t.Error("the list should refresh after the action")
	}
}

func TestAliasModalCancelAndEmpty(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText("a")) // devvm:5432 (db)
	m, _ = step(t, m, keyCode(tea.KeyEscape))
	if m.mode != modeTable || len(f.alias.calls) != 0 {
		t.Errorf("esc: mode=%v calls=%v", m.mode, f.alias.calls)
	}

	m, _ = step(t, m, keyText("a"))
	m, _ = step(t, m, keyCode(tea.KeyBackspace))
	m, _ = step(t, m, keyCode(tea.KeyBackspace))
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeAlias || cmd != nil || len(f.alias.calls) != 0 {
		t.Errorf("empty alias must be rejected inline (mode=%v)", m.mode)
	}
}

func TestForgetConfirm(t *testing.T) {
	tests := []struct {
		name      string
		downs     int
		target    string
		force     bool
		title     string
		wantClose bool
	}{
		{name: "up row forces", downs: 0, target: "devvm:5432", force: true, title: "Forget devvm:5432 (db)?", wantClose: true},
		{name: "stale row forces", downs: 1, target: "devvm:8080", force: true, title: "Forget devvm:8080 (web)?", wantClose: true},
		{name: "down row does not force", downs: 2, target: "other:3000", force: false, title: "Forget other:3000?", wantClose: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakes()
			m := loaded(t, f)
			m = moveDown(t, m, tt.downs)
			m, _ = step(t, m, keyText("x"))
			if m.mode != modeForget {
				t.Fatalf("mode = %v, want the forget confirmation", m.mode)
			}
			v := plain(m)
			for _, want := range []string{tt.title, "Removes the remembered local port and alias.", "y confirm · n/esc cancel"} {
				if !strings.Contains(v, want) {
					t.Errorf("modal missing %q:\n%s", want, v)
				}
			}
			if got := strings.Contains(v, "The tunnel will be closed."); got != tt.wantClose {
				t.Errorf("closing notice shown = %v, want %v", got, tt.wantClose)
			}
			if len(f.forget.calls) != 0 {
				t.Fatal("Forget called before the confirmation")
			}

			m, cmd := step(t, m, keyText("y"))
			if m.mode != modeTable {
				t.Errorf("mode = %v, want the table", m.mode)
			}
			res, found := actionResult(cmd)
			if !found || res.err != nil {
				t.Fatalf("action result = %+v (found=%v)", res, found)
			}
			if len(f.forget.calls) != 1 || f.forget.calls[0] != (forgetCall{target: tt.target, force: tt.force}) {
				t.Fatalf("forget calls = %+v, want %s force=%v", f.forget.calls, tt.target, tt.force)
			}
			m, _ = step(t, m, res)
			if v := plain(m); !strings.Contains(v, "✓ Forgot "+tt.target) {
				t.Errorf("status wrong:\n%s", v)
			}
		})
	}
}

func TestForgetCancel(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{keyText("n"), keyCode(tea.KeyEscape)} {
		f := newFakes()
		m := loaded(t, f)
		m, _ = step(t, m, keyText("x"))
		m, cmd := step(t, m, k)
		if m.mode != modeTable || cmd != nil || len(f.forget.calls) != 0 {
			t.Errorf("%v: mode=%v cmd=%v calls=%v, want a plain cancel", k, m.mode, cmd != nil, f.forget.calls)
		}
	}
	// Other keys keep the confirmation open.
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText("x"))
	m, cmd := step(t, m, keyText("d"))
	if m.mode != modeForget || cmd != nil || len(f.down.calls) != 0 {
		t.Errorf("stray key: mode=%v cmd=%v", m.mode, cmd != nil)
	}
}

func TestMarksToggleAndSurviveRefresh(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText(" ")) // devvm:5432
	m = moveDown(t, m, 2)
	m, _ = step(t, m, keyText(" ")) // other:3000
	if len(m.marks) != 2 {
		t.Fatalf("marks = %d, want 2", len(m.marks))
	}
	v := plain(m)
	if got := strings.Count(v, "◆"); got != 3 { // two rows + header badge
		t.Errorf("◆ count = %d, want 3:\n%s", got, v)
	}
	if !strings.Contains(v, "2 marked") {
		t.Errorf("header should show the mark count:\n%s", v)
	}

	// A refresh keeps the marks of rows that are still there...
	next := sampleTunnels()
	slices.Reverse(next)
	m, _ = step(t, m, tunnelsMsg{tunnels: next})
	if len(m.marks) != 2 {
		t.Errorf("marks after refresh = %d, want 2", len(m.marks))
	}
	// ...and drops those whose row vanished.
	m, _ = step(t, m, tunnelsMsg{tunnels: sampleTunnels()[:1]})
	if _, ok := m.marks[forwarding.Key{Host: "devvm", Remote: 5432}]; !ok || len(m.marks) != 1 {
		t.Errorf("marks after removal = %v, want only devvm:5432", m.marks)
	}

	// Toggle off, then esc clears whatever is left.
	m, _ = step(t, m, keyText(" "))
	if len(m.marks) != 0 {
		t.Errorf("toggle off: marks = %v", m.marks)
	}
	m, _ = step(t, m, keyText(" "))
	m, _ = step(t, m, keyCode(tea.KeyEscape))
	if len(m.marks) != 0 || strings.Contains(plain(m), "marked") {
		t.Errorf("esc should clear marks: %v", m.marks)
	}
}

func TestEscKeepsMarksWhileFilterActive(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText(" "))
	m, _ = step(t, m, keyText("/"))
	m = typeText(t, m, "db")
	m, _ = step(t, m, keyCode(tea.KeyEnter))
	m, _ = step(t, m, keyCode(tea.KeyEscape)) // clears the filter only
	if len(m.marks) != 1 || len(m.table.rows) != 4 {
		t.Errorf("marks=%d rows=%d, want 1/4", len(m.marks), len(m.table.rows))
	}
}

func TestSaveProfileAcrossHostsIsRejected(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText(" ")) // devvm:5432
	m = moveDown(t, m, 2)
	m, _ = step(t, m, keyText(" ")) // other:3000
	m, cmd := step(t, m, keyText("P"))
	if m.mode != modeTable || cmd != nil {
		t.Errorf("mode=%v cmd=%v, want no modal", m.mode, cmd != nil)
	}
	if !m.statusErr || !strings.Contains(plain(m), "✗ Marked forwards span several hosts") {
		t.Errorf("status = %q (err=%v)", m.status, m.statusErr)
	}
	if len(m.marks) != 2 {
		t.Error("marks must be kept")
	}
}

func TestSaveProfileFlow(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText(" ")) // devvm:5432
	m = moveDown(t, m, 3)
	m, _ = step(t, m, keyText(" ")) // devvm:3000

	m, _ = step(t, m, keyText("P"))
	if m.mode != modeSaveProf {
		t.Fatalf("mode = %v, want the save-profile modal", m.mode)
	}
	v := plain(m)
	for _, want := range []string{"Save profile", "devvm · 2 ports", "3000, 5432", "profile name", "enter save · esc cancel"} {
		if !strings.Contains(v, want) {
			t.Errorf("modal missing %q:\n%s", want, v)
		}
	}

	// Invalid name: inline error, no call.
	m = typeText(t, m, "Bad Name")
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	if m.mode != modeSaveProf || cmd != nil || len(f.profileSave.calls) != 0 {
		t.Fatalf("invalid: mode=%v cmd=%v calls=%v", m.mode, cmd != nil, f.profileSave.calls)
	}
	if !strings.Contains(plain(m), "✗ profile") {
		t.Errorf("inline error missing:\n%s", plain(m))
	}

	// Esc keeps the marks.
	esc, _ := step(t, m, keyCode(tea.KeyEscape))
	if esc.mode != modeTable || len(esc.marks) != 2 {
		t.Errorf("esc: mode=%v marks=%d, want the table and 2 marks", esc.mode, len(esc.marks))
	}

	// Fix the name and save.
	for range len("Bad Name") {
		m, _ = step(t, m, keyCode(tea.KeyBackspace))
	}
	m = typeText(t, m, "app")
	m, cmd = step(t, m, keyCode(tea.KeyEnter))
	res, found := actionResult(cmd)
	if !found || res.err != nil {
		t.Fatalf("action result = %+v (found=%v)", res, found)
	}
	want := saveCall{host: "devvm", name: "app", targets: []string{"3000", "5432"}}
	if len(f.profileSave.calls) != 1 || f.profileSave.calls[0].host != want.host ||
		f.profileSave.calls[0].name != want.name || !slices.Equal(f.profileSave.calls[0].targets, want.targets) {
		t.Fatalf("save calls = %+v, want %+v", f.profileSave.calls, want)
	}
	m, _ = step(t, m, res)
	if v := plain(m); !strings.Contains(v, "✓ Profile saved: @app (2 ports)") {
		t.Errorf("status wrong:\n%s", v)
	}
	if len(m.marks) != 0 {
		t.Errorf("marks = %v, want them cleared", m.marks)
	}
}

func TestSaveProfileUsesCursorRowWithoutMarks(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m = moveDown(t, m, 1) // devvm:8080
	m, _ = step(t, m, keyText("P"))
	m = typeText(t, m, "web")
	m, cmd := step(t, m, keyCode(tea.KeyEnter))
	res, _ := actionResult(cmd)
	if len(f.profileSave.calls) != 1 || !slices.Equal(f.profileSave.calls[0].targets, []string{"8080"}) {
		t.Fatalf("save calls = %+v, want [8080]", f.profileSave.calls)
	}
	m, _ = step(t, m, res)
	if !strings.Contains(plain(m), "✓ Profile saved: @web (1 port)") {
		t.Errorf("status = %q", m.status)
	}
}

func TestCopyURL(t *testing.T) {
	tests := []struct {
		name   string
		downs  int
		want   string
		isErr  bool
		hasCmd bool
	}{
		{name: "http", downs: 3, want: "✓ Copied http://localhost:3000", hasCmd: true},
		{name: "non-http", downs: 0, want: "✓ Copied localhost:5432", hasCmd: true},
		{name: "stale", downs: 1, want: "✗ Tunnel is not up: devvm:8080", isErr: true},
		{name: "down", downs: 2, want: "✗ Tunnel is not up: other:3000", isErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loaded(t, newFakes())
			m = moveDown(t, m, tt.downs)
			m, cmd := step(t, m, keyText("y"))
			if (cmd != nil) != tt.hasCmd {
				t.Errorf("cmd = %v, want %v", cmd != nil, tt.hasCmd)
			}
			if m.statusErr != tt.isErr || !strings.Contains(plain(m), tt.want) {
				t.Errorf("status = %q (err=%v), want %q", m.status, m.statusErr, tt.want)
			}
		})
	}
}

func TestHelpMentionsNewKeys(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("?"))
	v := plain(m)
	for _, want := range []string{"rename alias", "forget forward", "mark forward", "save marked as profile", "copy URL"} {
		if !strings.Contains(v, want) {
			t.Errorf("expanded help missing %q:\n%s", want, v)
		}
	}
}

func TestDepsValidateRequiresNewUseCases(t *testing.T) {
	for name, mutate := range map[string]func(*Deps){
		"Alias":       func(d *Deps) { d.Alias = nil },
		"Forget":      func(d *Deps) { d.Forget = nil },
		"ProfileSave": func(d *Deps) { d.ProfileSave = nil },
	} {
		d := newFakes().deps()
		mutate(&d)
		if err := d.validate(); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: validate error = %v", name, err)
		}
	}
}

func TestViewFitsTerminalWithDialogsAndMarks(t *testing.T) {
	long := append(sampleTunnels(), forwarding.Tunnel{
		PortMapping: forwarding.PortMapping{Host: "devvm", Remote: 8443, Local: 18443, Alias: "an-extremely-long-alias-name"},
		Status:      forwarding.StatusUp,
	})
	sizes := [][2]int{{120, 32}, {100, 28}, {80, 24}, {70, 20}}
	scenarios := []struct {
		name  string
		setup func(t *testing.T, m Model) Model
	}{
		{"marks", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText(" "))
			m = moveDown(t, m, 1)
			m, _ = step(t, m, keyText(" "))
			return m
		}},
		{"marks with watch", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("w"))
			m, _ = step(t, m, keyText(" "))
			return m
		}},
		{"alias", func(t *testing.T, m Model) Model { m, _ = step(t, m, keyText("a")); return m }},
		{"alias error", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("a"))
			m = typeText(t, m, "!-a-very-long-invalid-alias-that-keeps-going-and-going")
			m, _ = step(t, m, keyCode(tea.KeyEnter))
			return m
		}},
		{"forget up", func(t *testing.T, m Model) Model { m, _ = step(t, m, keyText("x")); return m }},
		{"forget down", func(t *testing.T, m Model) Model {
			m = moveDown(t, m, 2)
			m, _ = step(t, m, keyText("x"))
			return m
		}},
		{"save profile", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText(" "))
			m = moveDown(t, m, 1)
			m, _ = step(t, m, keyText(" "))
			m, _ = step(t, m, keyText("P"))
			return m
		}},
		{"save profile error", func(t *testing.T, m Model) Model {
			m, _ = step(t, m, keyText("P"))
			m = typeText(t, m, "Bad Name")
			m, _ = step(t, m, keyCode(tea.KeyEnter))
			return m
		}},
		{"help", func(t *testing.T, m Model) Model { m, _ = step(t, m, keyText("?")); return m }},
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
