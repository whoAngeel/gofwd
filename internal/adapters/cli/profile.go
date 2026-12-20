package cli

import (
	"context"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// ProfileSaver saves a named set of remote ports for a host.
type ProfileSaver interface {
	Execute(ctx context.Context, h forwarding.Host, name forwarding.Profile, targets []string) (forwarding.ProfileEntry, error)
}

// ProfileLister reports saved profiles; an empty host means all hosts.
type ProfileLister interface {
	Execute(ctx context.Context, h forwarding.Host) ([]forwarding.ProfileEntry, error)
}

// ProfileRemover deletes a saved profile.
type ProfileRemover interface {
	Execute(ctx context.Context, h forwarding.Host, name forwarding.Profile) error
}

func joinPorts(ps []forwarding.Port) string {
	s := make([]string, 0, len(ps))
	for _, p := range ps {
		s = append(s, p.String())
	}
	return strings.Join(s, ", ")
}

func newProfileCmd(d Deps, th theme) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "profile",
		Short: "Manage named sets of ports",
		Long: `Save a set of remote ports under a name and open or close them all at
once with @name, e.g. "gofwd up devvm @app" and "gofwd down @app".

Profiles are per host and store remote ports only.`,
	}
	cmd.AddCommand(
		newProfileSaveCmd(d.ProfileSave, th),
		newProfileLsCmd(d.ProfileList, th),
		newProfileRmCmd(d.ProfileRemove, th),
	)
	return cmd
}

func newProfileSaveCmd(ps ProfileSaver, th theme) *cobra.Command {
	return &cobra.Command{
		Use:   "save <host> <name> <port|alias|port=alias>...",
		Short: "Save a profile of ports for a host",
		Long: `Save the given ports under <name> for <host>, replacing any profile
with that name. Targets use the same syntax as "up", but nothing is opened.

port=alias also names the port; if it was never forwarded, a local port is
reserved for it as "up" would.`,
		Example: "  gofwd profile save devvm app 8080=web 5432=db 6379=redis 3000=api",
		Args:    cobra.MinimumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := ps.Execute(cmd.Context(), forwarding.Host(args[0]), forwarding.Profile(args[1]), args[2:])
			if err != nil {
				return err
			}
			_, _ = lipgloss.Fprintf(cmd.OutOrStdout(), "%s %s on %s (%s)\n",
				th.good.Render("saved"), th.alias.Render("@"+string(e.Name)), e.Host, joinPorts(e.Ports))
			return nil
		},
	}
}

func newProfileLsCmd(pl ProfileLister, th theme) *cobra.Command {
	return &cobra.Command{
		Use:     "ls [host]",
		Aliases: []string{"list"},
		Short:   "List saved profiles",
		Example: "  gofwd profile ls\n  gofwd profile ls devvm",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var host forwarding.Host
			if len(args) == 1 {
				host = forwarding.Host(args[0])
			}
			entries, err := pl.Execute(cmd.Context(), host)
			if err != nil {
				return fmt.Errorf("profile ls: %w", err)
			}
			out := cmd.OutOrStdout()
			if len(entries) == 0 {
				return th.printEmpty(out, "no saved profiles")
			}
			rows := make([]profileRow, 0, len(entries))
			for _, e := range entries {
				rows = append(rows, profileRow{host: string(e.Host), name: string(e.Name), ports: joinPorts(e.Ports)})
			}
			return th.renderProfiles(out, rows)
		},
	}
}

func newProfileRmCmd(pr ProfileRemover, th theme) *cobra.Command {
	return &cobra.Command{
		Use:     "rm <host> <name>",
		Short:   "Remove a saved profile",
		Long:    "Remove the profile <name> of <host>. Saved forwards and aliases are kept.",
		Example: "  gofwd profile rm devvm app",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			host, name := forwarding.Host(args[0]), forwarding.Profile(args[1])
			if err := pr.Execute(cmd.Context(), host, name); err != nil {
				return err
			}
			_, _ = lipgloss.Fprintf(cmd.OutOrStdout(), "%s %s on %s\n",
				th.good.Render("removed"), th.alias.Render("@"+string(name)), host)
			return nil
		},
	}
}
