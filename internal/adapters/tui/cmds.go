package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// Every function here returns a tea.Cmd: the use case runs outside Update, in
// the program's command goroutine, with the program context.

func (m Model) listCmd() tea.Cmd {
	ctx, list := m.ctx, m.deps.List
	return func() tea.Msg {
		tunnels, err := list.Execute(ctx, true)
		return tunnelsMsg{tunnels: tunnels, err: err}
	}
}

// upCmd opens one target on host: a remote port, or "@profile" when profile
// is true.
func (m Model) upCmd(host forwarding.Host, target string, profile bool) tea.Cmd {
	ctx, up := m.ctx, m.deps.Up
	label := string(host) + ":" + target
	if profile {
		label = target + " on " + string(host)
	}
	return func() tea.Msg {
		_, err := up.Execute(ctx, host, []string{target})
		if err != nil {
			return actionMsg{err: fmt.Errorf("up %s: %w", label, err)}
		}
		if profile {
			return actionMsg{text: "Profile started: " + target}
		}
		return actionMsg{text: "Tunnel started: " + string(host) + ":" + target}
	}
}

// upManyCmd opens several remote ports of host in one Up call.
func (m Model) upManyCmd(host forwarding.Host, ports []string) tea.Cmd {
	ctx, up := m.ctx, m.deps.Up
	keys := make([]string, 0, len(ports))
	for _, p := range ports {
		keys = append(keys, string(host)+":"+p)
	}
	label := strings.Join(keys, ", ")
	return func() tea.Msg {
		results, err := up.Execute(ctx, host, ports)
		if err != nil {
			if len(results) > 0 {
				started := make([]string, 0, len(results))
				for _, r := range results {
					started = append(started, r.Mapping.Key().String())
				}
				return actionMsg{err: fmt.Errorf("started %s; %w", strings.Join(started, ", "), err)}
			}
			return actionMsg{err: fmt.Errorf("up %s: %w", label, err)}
		}
		if len(ports) == 1 {
			return actionMsg{text: "Tunnel started: " + label}
		}
		return actionMsg{text: "Tunnels started: " + label}
	}
}

func (m Model) downCmd(t forwarding.Tunnel) tea.Cmd {
	ctx, down := m.ctx, m.deps.Down
	key := t.Key().String()
	return func() tea.Msg {
		if _, err := down.Execute(ctx, []string{key}, false); err != nil {
			return actionMsg{err: fmt.Errorf("down %s: %w", key, err)}
		}
		return actionMsg{text: "Tunnel stopped: " + key}
	}
}

func (m Model) openCmd(url string) tea.Cmd {
	ctx, open := m.ctx, m.deps.Open
	return func() tea.Msg {
		if err := open.Open(ctx, url); err != nil {
			return actionMsg{err: err}
		}
		return actionMsg{text: "Opened " + url}
	}
}

// restoreCmd is the manual restore (key r).
func (m Model) restoreCmd() tea.Cmd {
	ctx, restore := m.ctx, m.deps.Restore
	return func() tea.Msg {
		if _, err := restore.Execute(ctx, nil); err != nil {
			return actionMsg{err: fmt.Errorf("restore: %w", err), restore: true}
		}
		return actionMsg{text: "Tunnels restored", restore: true}
	}
}

// autoRestoreCmd is one background restore pass over every host.
func (m Model) autoRestoreCmd() tea.Cmd {
	ctx, restore := m.ctx, m.deps.Restore
	return func() tea.Msg {
		results, err := restore.Execute(ctx, nil)
		if err != nil {
			err = fmt.Errorf("auto-restore: %w", err)
		}
		return autoRestoreMsg{results: results, err: err}
	}
}

// watchTickCmd schedules the next auto-restore pass for the current toggle
// generation.
func (m Model) watchTickCmd() tea.Cmd {
	gen := m.watchGen
	return tea.Tick(m.watchEvery, func(time.Time) tea.Msg { return watchTickMsg{gen: gen} })
}

// loadScanHostsCmd loads the saved profiles, whose hosts feed the scan picker.
func (m Model) loadScanHostsCmd() tea.Cmd {
	ctx, pl := m.ctx, m.deps.ProfileList
	return func() tea.Msg {
		entries, err := pl.Execute(ctx, "")
		return scanHostsMsg{profiles: entries, err: err}
	}
}

func (m Model) scanCmd(host forwarding.Host) tea.Cmd {
	ctx, scan := m.ctx, m.deps.Scan
	return func() tea.Msg {
		entries, err := scan.Execute(ctx, host)
		if err != nil {
			err = fmt.Errorf("scan %s: %w", host, err)
		}
		return scanMsg{host: host, entries: entries, err: err}
	}
}

// restoreSummary turns the results of a restore pass into a status line.
// moved is true when some forward had to change its local port (a warning).
// The text is empty when nothing was restored.
func restoreSummary(results []app.RestoreResult) (text string, moved bool) {
	var restored, reassigned []app.RestoreResult
	for _, r := range results {
		if !r.Restored {
			continue
		}
		restored = append(restored, r)
		if r.Reassigned {
			reassigned = append(reassigned, r)
		}
	}
	switch {
	case len(reassigned) == 1:
		r := reassigned[0]
		return fmt.Sprintf("%s moved to local %s", r.Mapping.Key(), r.Mapping.Local), true
	case len(reassigned) > 1:
		return fmt.Sprintf("%d tunnels moved to new local ports", len(reassigned)), true
	case len(restored) == 1:
		return "Restored " + restored[0].Mapping.Key().String(), false
	case len(restored) > 1:
		return fmt.Sprintf("Restored %d tunnels", len(restored)), false
	}
	return "", false
}
