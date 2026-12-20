package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/whoAngeel/gofwd/internal/adapters/browser"
	"github.com/whoAngeel/gofwd/internal/adapters/sshexec"
	"github.com/whoAngeel/gofwd/internal/adapters/tui"
	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/discovery"
	"github.com/whoAngeel/gofwd/internal/ports"
)

const sshLogName = "ssh.log"

// runTUI wires the use cases with an ssh client that can never prompt on the
// terminal the TUI owns: BatchMode, no stdin, and stderr sent to a log file.
func runTUI(ctx context.Context, statePath string, store ports.StateStore, prober ports.PortProber, watch bool) error {
	dir := filepath.Dir(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating state dir %s: %w", dir, err)
	}
	logPath := filepath.Join(dir, sshLogName)
	// Must be an *os.File: the backgrounded `ssh -f` master inherits it, and a
	// pipe would make cmd.Wait hang until the master exits.
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("opening ssh log %s: %w", logPath, err)
	}
	defer func() { _ = logFile.Close() }()

	client := sshexec.New(sshexec.DefaultSocketDir(), nil, logFile, sshexec.WithSSHArgs("-o", "BatchMode=yes"))
	scanner := discovery.NewScanner(client)

	return tui.Run(ctx, tui.Deps{
		Scan:        app.NewScan(scanner, store),
		Watch:       watch,
		List:        app.NewList(store, client, prober),
		Up:          app.NewUp(store, client, prober),
		Down:        app.NewDown(store, client),
		Restore:     app.NewRestore(store, client, prober),
		Open:        browser.New(),
		ProfileList: app.NewProfileList(store),
		Alias:       app.NewAlias(store),
		Forget:      app.NewForget(store, client),
		ProfileSave: app.NewProfileSave(store, prober),
		LogPath:     logPath,
		Version:     version(),
	})
}
