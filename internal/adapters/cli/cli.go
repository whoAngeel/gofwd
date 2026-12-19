// Package cli wires the cobra command tree to the application use cases.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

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

// Lister reports active forwards.
type Lister interface {
	Execute(ctx context.Context) ([]forwarding.Tunnel, error)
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
	}
	root.AddCommand(newScanCmd(d.Scan), newUpCmd(d.Up, d.Open),newLsCmd(d.List), newDownCmd(d.Down))
	return root
}

func newTabWriter(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func newScanCmd(sc Scanner) *cobra.Command {
	return &cobra.Command{
		Use:   "scan <host>",
		Short: "List listening TCP ports on a remote host",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			host := forwarding.Host(args[0])
			entries, err := sc.Execute(cmd.Context(), host)
			if err != nil {
				return fmt.Errorf("scan: %w", err)
			}
			out := cmd.OutOrStdout()
			if len(entries) == 0 {
				_, err := fmt.Fprintf(out, "no listening TCP ports found on %s\n", host)
				return err
			}
			tw := newTabWriter(out)
			fmt.Fprintln(tw, "PORT\tPROCESS\tLOCAL\tALIAS")
			for _, e := range entries {
				local, alias := "-", "-"
				if e.Mapping != nil {
					local = e.Mapping.Local.String()
					alias = dash(string(e.Mapping.Alias))
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.Listener.Port, dash(e.Listener.Process), local, alias)
			}
			if err := tw.Flush(); err != nil {
				return fmt.Errorf("writing scan output: %w", err)
			}
			return nil
		},
	}
}

func newUpCmd(up Upper, op Opener) *cobra.Command {
	var open bool
	cmd := &cobra.Command{
		Use:   "up <host> <port|alias|port=alias>...",
		Short: "Open forwards to remote ports",
		Long: `Open forwards from local ports to remote ports on <host>.

Each target is a remote port, an alias saved earlier, or port=alias to
open a port and name it. The local port is the same as the remote one when
free, otherwise a stable alternative that is remembered for next time.`,
		Example: "  gofwd up devvm 8080 5432=db api\n  gofwd up devvm 3000 --open",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			host := forwarding.Host(args[0])
			results, execErr := up.Execute(cmd.Context(), host, args[1:])

			tw := newTabWriter(cmd.OutOrStdout())
			stderr := cmd.ErrOrStderr()
			for _, r := range results {
				status := "up"
				if r.AlreadyActive {
					status = "already up"
				}
				m := r.Mapping
				fmt.Fprintf(tw, "%s\t%s\t%s → %s\t%s\t%s\n",
					dash(string(m.Alias)), m.Host, m.Remote, m.Local, status, localURL(m.Local))
				if r.Reassigned {
					fmt.Fprintf(stderr, "warning: local port %s busy for %s:%s, using %s (saved)\n",
						r.PreviousLocal, m.Host, m.Remote, m.Local)
				}
				if r.Fallback {
					fmt.Fprintf(stderr, "warning: local port %s busy for %s:%s, using %s (saved)\n",
						m.Remote, m.Host, m.Remote, m.Local)
				}
			}
			flushErr := tw.Flush()
			if open && op != nil {
				for _, r := range results {
					if err := op.Open(cmd.Context(), localURL(r.Mapping.Local)); err != nil {
						fmt.Fprintf(stderr, "warning: %v\n", err)
					}
				}
			}
			if execErr != nil {
				return execErr
			}
			if flushErr != nil {
				return fmt.Errorf("writing up output: %w", flushErr)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&open, "open", false, "open each forwarded port in the browser")
	return cmd
}

func newLsCmd(l Lister) *cobra.Command {
	return &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List active tunnels",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			tunnels, err := l.Execute(cmd.Context())
			if err != nil {
				return fmt.Errorf("ls: %w", err)
			}
			out := cmd.OutOrStdout()
			if len(tunnels) == 0 {
				_, err := fmt.Fprintln(out, "no active tunnels")
				return err
			}
			tw := newTabWriter(out)
			fmt.Fprintln(tw, "ALIAS\tHOST\tREMOTE → LOCAL\tSTATUS\tURL")
			for _, t := range tunnels {
				fmt.Fprintf(tw, "%s\t%s\t%s → %s\t%s\t%s\n",
					dash(string(t.Alias)), t.Host, t.Remote, t.Local, t.Status.String(), localURL(t.Local))
			}
			if err := tw.Flush(); err != nil {
				return fmt.Errorf("writing ls output: %w", err)
			}
			return nil
		},
	}
}

func newDownCmd(dn Downer) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "down [alias|host:alias|host:port...]",
		Short: "Close forwards",
		Long: `Close forwards by alias, host:alias or host:port, or every active
forward with --all.

Aliases are unique per host. If an alias exists on several hosts, use
host:alias to say which one to close.`,
		Example: `  gofwd down db
  gofwd down devvm:db
  gofwd down devvm:8080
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
				fmt.Fprintf(out, "closed %s (%s:%s → %s)\n", name, m.Host, m.Remote, m.Local)
			}
			return execErr
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "close every active tunnel")
	return cmd
}
