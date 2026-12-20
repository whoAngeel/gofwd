// Package cli wires the cobra command tree to the application use cases.
package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// Upper opens forwards.
type Upper interface {
	Execute(ctx context.Context, h forwarding.Host, targets []string) ([]app.UpResult, error)
}

// Downer closes forwards.
type Downer interface {
	Execute(ctx context.Context, targets []string, all bool) ([]forwarding.PortMapping, error)
}

// Lister reports forwards; all includes the stopped ones.
type Lister interface {
	Execute(ctx context.Context, all bool) ([]forwarding.Tunnel, error)
}

// Scanner lists remote listeners.
type Scanner interface {
	Execute(ctx context.Context, h forwarding.Host) ([]app.ScanEntry, error)
}

// Opener opens a URL in the user's browser.
type Opener interface {
	Open(ctx context.Context, url string) error
}

// Deps holds the use cases the commands depend on.
type Deps struct {
	Up   Upper
	Down Downer
	List Lister
	Scan Scanner
	Open Opener

	Restore Restorer
	Alias   Aliaser
	Forget  Forgetter

	ProfileSave   ProfileSaver
	ProfileList   ProfileLister
	ProfileRemove ProfileRemover

	// TUI runs the interactive terminal UI; watch starts it with auto-restore
	// on. When nil, the tui command is not registered.
	TUI func(ctx context.Context, watch bool) error

	// IsTerminal reports whether stdin and stdout are terminals. When it is
	// true, bare "gofwd" opens the TUI; otherwise it prints help. Nil means
	// not a terminal.
	IsTerminal func() bool
}

func localURL(p forwarding.Port) string {
	return "http://localhost:" + p.String()
}

// NewRoot builds the gofwd command tree.
func NewRoot(d Deps) *cobra.Command {
	root := &cobra.Command{
		Use:           "gofwd",
		Short:         "Named, stable SSH tunnels to your remote dev VM",
		SilenceUsage:  true,
		SilenceErrors: true,
		// Args stays nil on purpose: cobra's legacy check rejects unknown
		// subcommands on a root that has subcommands, even with a RunE.
		RunE: func(cmd *cobra.Command, args []string) error {
			if d.TUI != nil && d.IsTerminal != nil && d.IsTerminal() {
				return d.TUI(cmd.Context(), true)
			}
			return cmd.Help()
		},
	}
	th := newTheme()
	root.AddCommand(
		newScanCmd(d.Scan, th), newUpCmd(d.Up, d.Open, th), newLsCmd(d.List, th), newDownCmd(d.Down, th),
		newRestoreCmd(d.Restore, th), newAliasCmd(d.Alias, th), newForgetCmd(d.Forget, th),
		newProfileCmd(d, th),
	)
	if d.TUI != nil {
		root.AddCommand(newTUICmd(d.TUI))
	}
	return root
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// sshPort is hidden from scan output by default: tunneling SSH over SSH is
// pointless and it is always present.
const sshPort forwarding.Port = 22

func newScanCmd(sc Scanner, th theme) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "scan <host>",
		Short: "List listening TCP ports on a remote host",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			host := forwarding.Host(args[0])
			entries, err := sc.Execute(cmd.Context(), host)
			if err != nil {
				return fmt.Errorf("scan: %w", err)
			}
			if !all {
				entries = slices.DeleteFunc(entries, func(e app.ScanEntry) bool {
					return e.Listener.Port == sshPort
				})
			}
			out := cmd.OutOrStdout()
			if len(entries) == 0 {
				return th.printEmpty(out, fmt.Sprintf("no listening TCP ports found on %s", host))
			}
			rows := make([]scanRow, 0, len(entries))
			for _, e := range entries {
				local, alias := "-", "-"
				if e.Mapping != nil {
					local = e.Mapping.Local.String()
					alias = dash(string(e.Mapping.Alias))
				}
				rows = append(rows, scanRow{
					port:    e.Listener.Port.String(),
					process: dash(e.Listener.Process),
					local:   local,
					alias:   alias,
				})
			}
			return th.renderScan(out, rows)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "also show the SSH port (22)")
	return cmd
}

func newUpCmd(up Upper, op Opener, th theme) *cobra.Command {
	var open bool
	cmd := &cobra.Command{
		Use:   "up <host> <port|alias|port=alias|@profile>...",
		Short: "Open forwards to remote ports",
		Long: `Open forwards from local ports to remote ports on <host>.

Each target is a remote port, an alias saved earlier, port=alias to
open a port and name it, or @profile to open every port of a saved
profile (see "gofwd profile"). The local port is the same as the remote
one when free, otherwise a stable alternative that is remembered for next
time.`,
		Example: "  gofwd up devvm 8080 5432=db api\n  gofwd up devvm 3000 --open\n  gofwd up devvm @app\n  gofwd up devvm @app 9000",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			host := forwarding.Host(args[0])
			results, execErr := up.Execute(cmd.Context(), host, args[1:])

			stderr := cmd.ErrOrStderr()
			rows := make([]tunnelRow, 0, len(results))
			for _, r := range results {
				status := "up"
				if r.AlreadyActive {
					status = "already up"
				}
				m := r.Mapping
				rows = append(rows, tunnelRow{
					alias:  dash(string(m.Alias)),
					host:   string(m.Host),
					ports:  fmt.Sprintf("%s → %s", m.Remote, m.Local),
					status: status,
					url:    localURL(m.Local),
				})
				if r.Reassigned {
					th.printWarning(stderr, fmt.Sprintf("local port %s busy for %s:%s, using %s (saved)",
						r.PreviousLocal, m.Host, m.Remote, m.Local))
				}
				if r.Fallback {
					th.printWarning(stderr, fmt.Sprintf("local port %s busy for %s:%s, using %s (saved)",
						m.Remote, m.Host, m.Remote, m.Local))
				}
			}
			var flushErr error
			if len(rows) > 0 {
				flushErr = th.renderTunnels(cmd.OutOrStdout(), rows)
			}
			if open && op != nil {
				for _, r := range results {
					if err := op.Open(cmd.Context(), localURL(r.Mapping.Local)); err != nil {
						th.printWarning(stderr, err.Error())
					}
				}
			}
			if execErr != nil {
				return execErr
			}
			if flushErr != nil {
				return flushErr
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&open, "open", false, "open each forwarded port in the browser")
	return cmd
}

func newLsCmd(l Lister, th theme) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List active tunnels",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			tunnels, err := l.Execute(cmd.Context(), all)
			if err != nil {
				return fmt.Errorf("ls: %w", err)
			}
			out := cmd.OutOrStdout()
			if len(tunnels) == 0 {
				if all {
					return th.printEmpty(out, "no saved tunnels")
				}
				return th.printEmpty(out, "no active tunnels")
			}
			rows := make([]tunnelRow, 0, len(tunnels))
			for _, t := range tunnels {
				url := localURL(t.Local)
				if t.Status == forwarding.StatusDown {
					url = "-"
				}
				rows = append(rows, tunnelRow{
					alias:  dash(string(t.Alias)),
					host:   string(t.Host),
					ports:  fmt.Sprintf("%s → %s", t.Remote, t.Local),
					status: t.Status.String(),
					url:    url,
				})
			}
			return th.renderTunnels(out, rows)
		},
	}
	cmd.Flags().BoolVarP(&all, "all", "a", false, "include stopped forwards")
	return cmd
}

func newDownCmd(dn Downer, th theme) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "down [alias|host:alias|host:port|@profile|host:@profile...]",
		Short: "Close forwards",
		Long: `Close forwards by alias, host:alias, host:port, @profile or
host:@profile, or every active forward with --all.

Aliases are unique per host. If an alias exists on several hosts, use
host:alias to say which one to close. A profile closes those of its
ports that are active; if the same profile name exists on several hosts,
use host:@profile.`,
		Example: `  gofwd down db
  gofwd down devvm:db
  gofwd down devvm:8080
  gofwd down @app
  gofwd down devvm:@app
  gofwd down --all`,
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case all && len(args) > 0:
				return errors.New("--all cannot be combined with explicit targets")
			case !all && len(args) == 0:
				return errors.New("specify at least one alias or host:port, or use --all")
			}
			closed, execErr := dn.Execute(cmd.Context(), args, all)

			out := cmd.OutOrStdout()
			for _, m := range closed {
				name := string(m.Alias)
				if name == "" {
					name = m.Key().String()
				}
				_, _ = lipgloss.Fprintf(out, "%s %s (%s:%s → %s)\n",
					th.good.Render("closed"), th.alias.Render(name), m.Host, m.Remote, m.Local)
			}
			return execErr
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "close every active tunnel")
	return cmd
}
