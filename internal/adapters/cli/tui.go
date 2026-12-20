package cli

import (
	"context"

	"github.com/spf13/cobra"
)

func newTUICmd(run func(ctx context.Context, watch bool) error) *cobra.Command {
	var watch bool
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Open the interactive terminal UI",
		Long: `Open a full-screen view of your tunnels that refreshes every few
seconds. Open, close and restore forwards, scan hosts for listening ports,
open forwards in the browser and bring up saved profiles without leaving
the screen. Stopped forwards stay listed so you can bring them up again.

With --watch, auto-restore starts on: the UI restores stopped tunnels right
away and then every 10 seconds. Press w to toggle it. Running "gofwd" with no
arguments in a terminal is the same as "gofwd tui --watch".

ssh never prompts inside the UI (BatchMode) and its errors go to ssh.log in
the gofwd state directory. If a host needs a passphrase or host-key
confirmation, run "gofwd up <host> <port>" once from the shell first.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), watch)
		},
	}
	cmd.Flags().BoolVar(&watch, "watch", false, "start with auto-restore on")
	return cmd
}
