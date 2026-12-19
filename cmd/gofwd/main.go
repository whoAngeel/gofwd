// Command gofwd manages named, stable SSH tunnels to a remote dev VM.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"syscall"
	"time"

	"charm.land/fang/v2"

	"github.com/whoAngeel/gofwd/internal/adapters/browser"
	"github.com/whoAngeel/gofwd/internal/adapters/cli"
	"github.com/whoAngeel/gofwd/internal/adapters/netprobe"
	"github.com/whoAngeel/gofwd/internal/adapters/sshexec"
	"github.com/whoAngeel/gofwd/internal/adapters/state"
	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/discovery"
)

// lockTimeout bounds how long a command waits for another gofwd to finish.
const lockTimeout = 10 * time.Second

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

	// Hold the state lock for the whole command so concurrent invocations
	// cannot interleave their load-modify-save cycles.
	lockCtx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	unlock, err := store.Lock(lockCtx)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return err
	}
	defer func() {
		if err := unlock(); err != nil {
			fmt.Fprintln(os.Stderr, "warning:", err)
		}
	}()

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
	}

	return fang.Execute(
		context.Background(),
		cli.NewRoot(deps),
		fang.WithVersion(version()),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
	)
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
