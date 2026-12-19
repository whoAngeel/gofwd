// Command gofwd manages named, stable SSH tunnels to a remote dev VM.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"syscall"

	"charm.land/fang/v2"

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
	}

	return fang.Execute(
		context.Background(),
		cli.NewRoot(deps),
		fang.WithVersion(version()),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
	)
}

// version reports the module version embedded at build time, or "dev".
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
