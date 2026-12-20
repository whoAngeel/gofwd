// Command gofwd manages named, stable SSH tunnels to a remote dev VM.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"syscall"

	"charm.land/fang/v2"

	"github.com/whoAngeel/gofwd/internal/adapters/browser"
	"github.com/whoAngeel/gofwd/internal/adapters/cli"
	"github.com/whoAngeel/gofwd/internal/adapters/netprobe"
	"github.com/whoAngeel/gofwd/internal/adapters/sshexec"
	"github.com/whoAngeel/gofwd/internal/adapters/state"
	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/discovery"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	statePath, err := state.DefaultPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return err
	}

	// Mutations lock the state per operation (store.Update), so long-running
	// commands such as `restore --watch` do not block other gofwd commands.
	store := state.NewJSONStore(statePath)

	prober := netprobe.New()
	// Pass os.Stderr (an *os.File) directly, never a cobra/fang writer: the
	// backgrounded `ssh -f` master inherits it, and a pipe would make
	// cmd.Wait hang until the master exits.
	sshClient := sshexec.New(sshexec.DefaultSocketDir(), os.Stdin, os.Stderr)
	scanner := discovery.NewScanner(sshClient)

	deps := cli.Deps{
		Up:   app.NewUp(store, sshClient, prober),
		Down: app.NewDown(store, sshClient),
		List: app.NewList(store, sshClient, prober),
		Scan: app.NewScan(scanner, store),
		Open: browser.New(),

		Restore: app.NewRestore(store, sshClient, prober),
		Alias:   app.NewAlias(store),
		Forget:  app.NewForget(store, sshClient),

		ProfileSave:   app.NewProfileSave(store, prober),
		ProfileList:   app.NewProfileList(store),
		ProfileRemove: app.NewProfileRemove(store),

		TUI: func(ctx context.Context, watch bool) error {
			return runTUI(ctx, statePath, store, prober, watch)
		},
		IsTerminal: func() bool { return isTerminal(os.Stdin) && isTerminal(os.Stdout) },
	}

	return fang.Execute(
		context.Background(),
		cli.NewRoot(deps),
		fang.WithVersion(version()),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
	)
}

// isTerminal reports whether f is a character device (a terminal).
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// buildVersion is set at link time by GoReleaser (-X main.buildVersion=...).
// It is never written at runtime.
var buildVersion string

// version reports the release version: the linker-injected value, else the
// module version embedded by `go install ...@vX.Y.Z`, else "dev".
func version() string {
	if buildVersion != "" {
		return buildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
