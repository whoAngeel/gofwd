package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const (
	defaultWatchInterval = 10 * time.Second
	minWatchInterval     = time.Second
	timeLayout           = "15:04:05"
)

// Restorer re-establishes broken active forwards.
type Restorer interface {
	Execute(ctx context.Context, hosts []forwarding.Host) ([]app.RestoreResult, error)
}

// Aliaser renames the alias of a known forward.
type Aliaser interface {
	Execute(ctx context.Context, target string, a forwarding.Alias) (forwarding.PortMapping, error)
}

// Forgetter removes a forward from the saved state.
type Forgetter interface {
	Execute(ctx context.Context, target string, force bool) (forwarding.PortMapping, error)
}

func restoreStatus(r app.RestoreResult) string {
	if r.Reassigned {
		return "reassigned"
	}
	return "restored"
}

func reassignedMessage(r app.RestoreResult) string {
	m := r.Mapping
	return fmt.Sprintf("local port %s busy for %s:%s, using %s (saved)", r.PreviousLocal, m.Host, m.Remote, m.Local)
}

func newRestoreCmd(rs Restorer, th theme) *cobra.Command {
	var (
		watch    bool
		interval time.Duration
	)
	cmd := &cobra.Command{
		Use:   "restore [host...]",
		Short: "Re-establish active tunnels that stopped working",
		Long: `Re-establish active forwards whose connection or local port stopped
working, for the given hosts or for all hosts. Healthy tunnels are left
untouched. If a local port was taken by another process, a new one is
chosen and saved.

With --watch, keep checking every --interval and restore tunnels as they
break, until interrupted.`,
		Example: "  gofwd restore\n  gofwd restore devvm --watch --interval 30s",
		RunE: func(cmd *cobra.Command, args []string) error {
			if interval < minWatchInterval {
				return fmt.Errorf("--interval must be at least %s", minWatchInterval)
			}
			hosts := make([]forwarding.Host, 0, len(args))
			for _, a := range args {
				hosts = append(hosts, forwarding.Host(a))
			}
			if watch {
				return watchRestore(cmd.Context(), rs, hosts, interval, cmd.OutOrStdout(), cmd.ErrOrStderr(), th)
			}
			return restoreOnce(cmd.Context(), rs, hosts, cmd.OutOrStdout(), cmd.ErrOrStderr(), th)
		},
	}
	cmd.Flags().BoolVar(&watch, "watch", false, "keep running and restore tunnels as they break")
	cmd.Flags().DurationVar(&interval, "interval", defaultWatchInterval, "time between checks with --watch (min 1s)")
	return cmd
}

func restoreOnce(ctx context.Context, rs Restorer, hosts []forwarding.Host, out, errw io.Writer, th theme) error {
	results, execErr := rs.Execute(ctx, hosts)

	var rows []tunnelRow
	for _, r := range results {
		if !r.Restored {
			continue
		}
		m := r.Mapping
		rows = append(rows, tunnelRow{
			alias:  dash(string(m.Alias)),
			host:   string(m.Host),
			ports:  fmt.Sprintf("%s → %s", m.Remote, m.Local),
			status: restoreStatus(r),
			url:    localURL(m.Local),
		})
		if r.Reassigned {
			th.printWarning(errw, reassignedMessage(r))
		}
	}

	var outErr error
	switch {
	case len(rows) > 0:
		outErr = th.renderTunnels(out, rows)
	case execErr == nil && len(results) == 0:
		outErr = th.printEmpty(out, "no active tunnels")
	case execErr == nil:
		outErr = th.printEmpty(out, fmt.Sprintf("all %d tunnels healthy", len(results)))
	}
	if execErr != nil {
		return execErr
	}
	return outErr
}

func watchRestore(ctx context.Context, rs Restorer, hosts []forwarding.Host, interval time.Duration,
	out, errw io.Writer, th theme) error {
	if err := th.printEmpty(out, fmt.Sprintf("watching tunnels every %s (Ctrl+C to stop)", interval)); err != nil {
		return err
	}

	pass := func() {
		results, err := rs.Execute(ctx, hosts)
		if ctx.Err() != nil {
			return
		}
		for _, r := range results {
			if !r.Restored {
				continue
			}
			m := r.Mapping
			name := string(m.Alias)
			if name == "" {
				name = m.Key().String()
			}
			stamp := th.dim.Render(time.Now().Format(timeLayout))
			_, _ = lipgloss.Fprintf(out, "%s %s %s (%s:%s → %s)\n",
				stamp, th.good.Render(restoreStatus(r)), th.alias.Render(name), m.Host, m.Remote, m.Local)
			if r.Reassigned {
				_, _ = lipgloss.Fprintf(errw, "%s %s %s\n", th.dim.Render(time.Now().Format(timeLayout)),
					th.warn.Render("warning:"), reassignedMessage(r))
			}
		}
		if err != nil {
			_, _ = lipgloss.Fprintf(errw, "%s %s %s\n", th.dim.Render(time.Now().Format(timeLayout)),
				th.warn.Render("warning:"), err.Error())
		}
	}

	if ctx.Err() != nil {
		return nil
	}
	pass()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			pass()
		}
	}
}

func newAliasCmd(al Aliaser, th theme) *cobra.Command {
	return &cobra.Command{
		Use:     "alias <target> <alias>",
		Short:   "Rename the alias of a saved forward",
		Example: "  gofwd alias db postgres\n  gofwd alias devvm:8080 api",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := al.Execute(cmd.Context(), args[0], forwarding.Alias(args[1]))
			if err != nil {
				return err
			}
			_, _ = lipgloss.Fprintf(cmd.OutOrStdout(), "%s is now %s\n", m.Key(), th.alias.Render(string(m.Alias)))
			return nil
		},
	}
}

func newForgetCmd(fg Forgetter, th theme) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "forget <target>",
		Short: "Remove a saved forward from the state",
		Long: `Remove a forward (alias, host:alias or host:port) and its remembered
local port from the state. Active forwards need --force, which closes
them first.`,
		Example: "  gofwd forget db\n  gofwd forget devvm:8080 --force",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := fg.Execute(cmd.Context(), args[0], force)
			// A non-empty mapping means it was forgotten, even if a follow-up
			// step (closing the ssh master) reported an error.
			if m.Host != "" {
				_, _ = lipgloss.Fprintf(cmd.OutOrStdout(), "%s %s (local %s)\n", th.good.Render("forgot"), m.Key(), m.Local)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "close the forward first if it is active")
	return cmd
}
