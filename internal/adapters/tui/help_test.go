package tui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const wantShortFooter = "↑/↓ navigate · u up · d down · s scan · p profiles · / filter · ? more · q quit"

func TestShortFooterIsOneLine(t *testing.T) {
	for _, w := range []int{120, 80} {
		m := resized(t, loaded(t, newFakes()), w, 24)
		lines := m.footerLines(m.st)
		if len(lines) != 1 {
			t.Fatalf("width %d: footer has %d lines, want 1", w, len(lines))
		}
		if got := strings.TrimSpace(ansi.Strip(lines[0])); got != wantShortFooter {
			t.Errorf("width %d: footer = %q, want %q", w, got, wantShortFooter)
		}
		if lipgloss.Width(lines[0]) != w {
			t.Errorf("width %d: footer is %d cells wide", w, lipgloss.Width(lines[0]))
		}
		if strings.Contains(plain(m), "rename alias") {
			t.Errorf("width %d: the short footer view must not list every key", w)
		}
	}
}

func TestShortFooterGivesTheTableMoreRows(t *testing.T) {
	m := resized(t, loaded(t, newFakes()), 80, 24)
	if want := tableHeight(24, 0, 1); m.table.height != want {
		t.Errorf("table height = %d, want %d", m.table.height, want)
	}
}

func TestHelpOverlayOpensAndCloses(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("?"))
	if m.mode != modeHelp {
		t.Fatalf("mode = %v, want the help overlay", m.mode)
	}
	v := plain(m)
	for _, want := range []string{"Keyboard shortcuts", "Tunnels", "Edit", "Profiles", "View",
		"start tunnel", "save marked", "? or esc close", "╭", "╯"} {
		if !strings.Contains(v, want) {
			t.Errorf("overlay missing %q:\n%s", want, v)
		}
	}
	// 120 columns: the four groups sit side by side.
	lineWith(t, v, "Tunnels", "Edit", "Profiles", "View")

	m, _ = step(t, m, keyText("?"))
	if m.mode != modeTable {
		t.Errorf("? should close the overlay (mode=%v)", m.mode)
	}
	m, _ = step(t, m, keyText("?"))
	m, _ = step(t, m, keyCode(tea.KeyEscape))
	if m.mode != modeTable {
		t.Errorf("esc should close the overlay (mode=%v)", m.mode)
	}
}

func TestHelpOverlayStacksOnNarrowTerminals(t *testing.T) {
	m := resized(t, loaded(t, newFakes()), 80, 24)
	m, _ = step(t, m, keyText("?"))
	v := plain(m)
	lineWith(t, v, "Tunnels", "Edit")
	lineWith(t, v, "Profiles", "View")
}

func TestHelpOverlayCapturesKeys(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)
	m, _ = step(t, m, keyText("?"))
	for _, k := range []string{"u", "d", "r", "o", "s", "p", "/", "a", "x", "y", "w", " "} {
		var cmd tea.Cmd
		m, cmd = step(t, m, keyText(k))
		if cmd != nil {
			t.Errorf("%q must be ignored while help is open", k)
		}
	}
	if m.mode != modeHelp || m.filtering || m.watch {
		t.Errorf("mode=%v filtering=%v watch=%v, want the overlay and nothing else", m.mode, m.filtering, m.watch)
	}
	if len(f.up.calls)+len(f.down.calls)+len(f.open.urls)+f.restore.calls != 0 {
		t.Errorf("actions ran while help was open: %+v", f)
	}
}

func TestHelpOverlayQuits(t *testing.T) {
	m := loaded(t, newFakes())
	m, _ = step(t, m, keyText("?"))
	_, cmd := step(t, m, keyText("q"))
	if cmd == nil {
		t.Fatal("q must quit from the help overlay")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("command did not quit")
	}
}

func TestHelpOverlayFitsTerminal(t *testing.T) {
	for _, sz := range [][2]int{{120, 32}, {100, 28}, {80, 24}, {70, 20}, {50, 12}} {
		t.Run(strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
			m := resized(t, loaded(t, newFakes()), sz[0], sz[1])
			m, _ = step(t, m, keyText("?"))
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != sz[1] {
				t.Errorf("lines = %d, want %d", len(lines), sz[1])
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w > sz[0] {
					t.Errorf("line %d is %d cells wide, max %d", i, w, sz[0])
				}
			}
			if v := plain(m); !strings.Contains(v, "Keyboard shortcuts") || !strings.Contains(v, "? or esc close") {
				t.Errorf("overlay lost its title or footer:\n%s", v)
			}
		})
	}
}
