// Package sshexec implements tunnels and remote execution using the system
// ssh binary with ControlMaster multiplexing.
package sshexec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Client drives the system ssh binary.
type Client struct {
	sshPath   string
	socketDir string
	stdin     io.Reader
	stderr    io.Writer
	sshArgs   []string
}

// Option configures a Client.
type Option func(*Client)

// WithSSHArgs adds extra arguments (for example "-F", "path") placed right
// after the ssh binary in every invocation.
func WithSSHArgs(args ...string) Option {
	return func(c *Client) { c.sshArgs = append(c.sshArgs, args...) }
}

var (
	_ ports.Tunneler     = (*Client)(nil)
	_ ports.RemoteRunner = (*Client)(nil)
)

// New returns a Client. stdin and stderr are passed straight to ssh when it
// starts a master so the user can answer passphrase and host-key prompts.
func New(socketDir string, stdin io.Reader, stderr io.Writer, opts ...Option) *Client {
	c := &Client{sshPath: "ssh", socketDir: socketDir, stdin: stdin, stderr: stderr}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// DefaultSocketDir returns $XDG_RUNTIME_DIR/gofwd, or a per-user directory
// under the OS temp dir.
func DefaultSocketDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "gofwd")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("gofwd-%d", os.Getuid()))
}

// socketPath is kept short: unix socket paths are limited to ~104 bytes.
func (c *Client) socketPath(h forwarding.Host) string {
	sum := sha256.Sum256([]byte(h))
	return filepath.Join(c.socketDir, hex.EncodeToString(sum[:])[:12]+".sock")
}

func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	all := make([]string, 0, len(c.sshArgs)+len(args))
	all = append(all, c.sshArgs...)
	all = append(all, args...)
	return exec.CommandContext(ctx, c.sshPath, all...)
}

func (c *Client) controlArgs(h forwarding.Host, op string) []string {
	return []string{"-o", "ControlPath=" + c.socketPath(h), "-O", op}
}

// Alive reports whether the master connection for h responds.
func (c *Client) Alive(ctx context.Context, h forwarding.Host) (bool, error) {
	if err := h.Validate(); err != nil {
		return false, err
	}
	sock := c.socketPath(h)
	if _, err := os.Stat(sock); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("checking socket for %s: %w", h, err)
	}
	args := append(c.controlArgs(h, "check"), "--", string(h))
	err := c.command(ctx, args...).Run()
	if err == nil {
		return true, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, fmt.Errorf("checking master for %s: %w", h, ctxErr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, fmt.Errorf("checking master for %s: %w", h, err)
}

func (c *Client) ensureMaster(ctx context.Context, h forwarding.Host) error {
	alive, err := c.Alive(ctx, h)
	if err != nil {
		return err
	}
	if alive {
		return nil
	}
	if err := os.MkdirAll(c.socketDir, 0o700); err != nil {
		return fmt.Errorf("creating socket dir %s: %w", c.socketDir, err)
	}
	// Remove a stale socket left by a dead master.
	if err := os.Remove(c.socketPath(h)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing stale socket for %s: %w", h, err)
	}
	args := []string{
		"-M", "-N", "-f",
		"-o", "ControlMaster=yes",
		"-o", "ControlPath=" + c.socketPath(h),
		"-o", "ControlPersist=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
		"--", string(h),
	}
	cmd := c.command(ctx, args...)
	cmd.Stdin = c.stdin
	// Stderr must be the caller's writer passed straight through (not a
	// buffer or pipe): the backgrounded child inherits it and Wait would hang.
	cmd.Stderr = c.stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("starting ssh master for %s: %w", h, err)
	}
	return nil
}

func forwardSpec(m forwarding.PortMapping) string {
	return fmt.Sprintf("127.0.0.1:%d:localhost:%d", m.Local, m.Remote)
}

func validateMapping(m forwarding.PortMapping) error {
	if err := m.Host.Validate(); err != nil {
		return err
	}
	if err := m.Remote.Validate(); err != nil {
		return err
	}
	return m.Local.Validate()
}

func (c *Client) control(ctx context.Context, op string, m forwarding.PortMapping) error {
	args := append(c.controlArgs(m.Host, op), "-L", forwardSpec(m), "--", string(m.Host))
	out, err := c.command(ctx, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ssh -O %s %s: %w: %s", op, forwardSpec(m), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Forward opens a local forward bound to 127.0.0.1 only.
func (c *Client) Forward(ctx context.Context, m forwarding.PortMapping) error {
	if err := validateMapping(m); err != nil {
		return err
	}
	if err := c.ensureMaster(ctx, m.Host); err != nil {
		return err
	}
	return c.control(ctx, "forward", m)
}

// Cancel closes a single forward.
func (c *Client) Cancel(ctx context.Context, m forwarding.PortMapping) error {
	if err := validateMapping(m); err != nil {
		return err
	}
	return c.control(ctx, "cancel", m)
}

// Shutdown closes the master connection and all its forwards.
func (c *Client) Shutdown(ctx context.Context, h forwarding.Host) error {
	alive, err := c.Alive(ctx, h)
	if err != nil {
		return err
	}
	if !alive {
		return nil
	}
	args := append(c.controlArgs(h, "exit"), "--", string(h))
	out, err := c.command(ctx, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("closing master for %s: %w: %s", h, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Run executes cmd on h and returns stdout. It reuses the master connection
// if present, else connects directly. cmd must be a trusted constant: it is
// interpreted by the remote shell.
func (c *Client) Run(ctx context.Context, h forwarding.Host, cmd string) (string, error) {
	if err := h.Validate(); err != nil {
		return "", err
	}
	args := []string{
		"-o", "ControlMaster=no",
		"-o", "ConnectTimeout=10",
		"-o", "ControlPath=" + c.socketPath(h),
		"--", string(h), cmd,
	}
	var stdout, stderr bytes.Buffer
	ec := c.command(ctx, args...)
	ec.Stdin = c.stdin
	ec.Stdout = &stdout
	ec.Stderr = &stderr
	if err := ec.Run(); err != nil {
		return "", fmt.Errorf("running %q on %s: %w: %s", cmd, h, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
