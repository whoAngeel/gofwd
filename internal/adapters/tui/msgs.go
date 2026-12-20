package tui

import (
	"time"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// tickMsg triggers a periodic refresh of the tunnel list.
type tickMsg time.Time

// tunnelsMsg carries the result of the List use case.
type tunnelsMsg struct {
	tunnels []forwarding.Tunnel
	err     error
}

// actionMsg carries the result of a user action (up, down, open, restore).
// text is the human readable success message; err takes precedence over it.
// restore is true for the manual restore action, so the in-flight flag it
// shares with auto-restore can be cleared.
type actionMsg struct {
	text    string
	err     error
	restore bool
	// clearMarks drops the marked rows after a successful profile save.
	clearMarks bool
}

// profilesMsg carries the result of the ProfileList use case.
type profilesMsg struct {
	entries []forwarding.ProfileEntry
	err     error
}

// scanHostsMsg carries the saved profiles used to build the scan host picker.
type scanHostsMsg struct {
	profiles []forwarding.ProfileEntry
	err      error
}

// scanMsg carries the result of the Scan use case.
type scanMsg struct {
	host    forwarding.Host
	entries []app.ScanEntry
	err     error
}

// watchTickMsg fires the next auto-restore pass. gen ties it to the toggle
// that started its chain, so stale chains die out.
type watchTickMsg struct{ gen int }

// autoRestoreMsg carries the result of a background restore pass.
type autoRestoreMsg struct {
	results []app.RestoreResult
	err     error
}
