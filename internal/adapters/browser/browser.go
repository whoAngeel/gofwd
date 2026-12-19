// Package browser opens URLs in the user's default web browser.
package browser

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

// Opener launches the platform's default browser.
type Opener struct{}

// New builds an Opener.
func New() Opener {
	return Opener{}
}

// Open opens url in the default browser.
func (Opener) Open(ctx context.Context, url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", url)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", url)
	}
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("opening %s in browser: %w", url, err)
	}
	return nil
}
