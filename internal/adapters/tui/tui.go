// Package tui implements the interactive terminal UI (gofwd tui) with Bubble
// Tea. It depends only on small consumer-side interfaces satisfied by the
// application use cases.
package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// Lister reports forwards; all includes the stopped ones.
type Lister interface {
	Execute(ctx context.Context, all bool) ([]forwarding.Tunnel, error)
}

// Scanner lists the listening ports of a remote host.
type Scanner interface {
	Execute(ctx context.Context, h forwarding.Host) ([]app.ScanEntry, error)
}

// Upper opens forwards.
type Upper interface {
	Execute(ctx context.Context, h forwarding.Host, targets []string) ([]app.UpResult, error)
}

// Downer closes forwards.
type Downer interface {
	Execute(ctx context.Context, targets []string, all bool) ([]forwarding.PortMapping, error)
}

// Restorer re-establishes broken active forwards.
type Restorer interface {
	Execute(ctx context.Context, hosts []forwarding.Host) ([]app.RestoreResult, error)
}

// Opener opens a URL in the user's browser.
type Opener interface {
	Open(ctx context.Context, url string) error
}

// ProfileLister reports saved profiles; an empty host means all hosts.
type ProfileLister interface {
	Execute(ctx context.Context, h forwarding.Host) ([]forwarding.ProfileEntry, error)
}

// Aliaser renames the alias of a forward; target is "host:port".
type Aliaser interface {
	Execute(ctx context.Context, target string, alias forwarding.Alias) (forwarding.PortMapping, error)
}

// Forgetter removes a remembered forward; force closes an active one first.
type Forgetter interface {
	Execute(ctx context.Context, target string, force bool) (forwarding.PortMapping, error)
}

// ProfileSaver stores a named set of remote ports of a host.
type ProfileSaver interface {
	Execute(ctx context.Context, h forwarding.Host, name forwarding.Profile, targets []string) (forwarding.ProfileEntry, error)
}

// Deps holds the use cases the TUI depends on.
type Deps struct {
	List        Lister
	Up          Upper
	Down        Downer
	Restore     Restorer
	Open        Opener
	ProfileList ProfileLister
	Scan        Scanner
	Alias       Aliaser
	Forget      Forgetter
	ProfileSave ProfileSaver

	// Watch starts the TUI with auto-restore on.
	Watch bool

	// LogPath is where ssh's stderr goes while the TUI runs. It is only used
	// to build error messages.
	LogPath string

	// Version is the gofwd version shown in the header.
	Version string
}

func (d Deps) validate() error {
	switch {
	case d.List == nil:
		return errors.New("tui: List dependency is required")
	case d.Up == nil:
		return errors.New("tui: Up dependency is required")
	case d.Down == nil:
		return errors.New("tui: Down dependency is required")
	case d.Restore == nil:
		return errors.New("tui: Restore dependency is required")
	case d.Open == nil:
		return errors.New("tui: Open dependency is required")
	case d.ProfileList == nil:
		return errors.New("tui: ProfileList dependency is required")
	case d.Scan == nil:
		return errors.New("tui: Scan dependency is required")
	case d.Alias == nil:
		return errors.New("tui: Alias dependency is required")
	case d.Forget == nil:
		return errors.New("tui: Forget dependency is required")
	case d.ProfileSave == nil:
		return errors.New("tui: ProfileSave dependency is required")
	}
	return nil
}

// Run starts the TUI and blocks until the user quits or ctx is cancelled.
func Run(ctx context.Context, d Deps) error {
	if err := d.validate(); err != nil {
		return err
	}
	p := tea.NewProgram(New(ctx, d), tea.WithContext(ctx))
	if _, err := p.Run(); err != nil {
		if ctx.Err() != nil && errors.Is(err, tea.ErrProgramKilled) {
			return nil
		}
		return fmt.Errorf("running tui: %w", err)
	}
	return nil
}
