package discovery_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/whoAngeel/gofwd/internal/discovery"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const (
	cmdSS      = "ss -tlnpH"
	cmdNetstat = "netstat -tlnp"
	cmdLsof    = "lsof -nP -iTCP -sTCP:LISTEN"
)

const (
	ssOut      = `LISTEN 0 128 0.0.0.0:22 0.0.0.0:* users:(("sshd",pid=1,fd=3))` + "\n"
	netstatOut = "tcp 0 0 0.0.0.0:8080 0.0.0.0:* LISTEN 2/node\n"
	lsofOut    = "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"postgres 3 pg 5u IPv4 1 0t0 TCP *:5432 (LISTEN)\n"
)

type reply struct {
	out string
	err error
}

// fakeRunner is a ports.RemoteRunner that answers from a command map and
// records the commands it was asked to run.
type fakeRunner struct {
	replies map[string]reply
	onRun   func(cmd string)

	mu    sync.Mutex
	calls []string
}

func (f *fakeRunner) Run(_ context.Context, _ forwarding.Host, cmd string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, cmd)
	f.mu.Unlock()
	if f.onRun != nil {
		f.onRun(cmd)
	}
	r, ok := f.replies[cmd]
	if !ok {
		return "", fmt.Errorf("unexpected command %q", cmd)
	}
	return r.out, r.err
}

func (f *fakeRunner) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func TestScannerFallbackChain(t *testing.T) {
	t.Parallel()

	errSS := errors.New("ss: command not found")
	errNetstat := errors.New("netstat: command not found")
	errLsof := errors.New("lsof: command not found")

	tests := []struct {
		name         string
		replies      map[string]reply
		want         []forwarding.Listener
		wantCommands []string
	}{
		{
			"ss succeeds",
			map[string]reply{cmdSS: {out: ssOut}},
			[]forwarding.Listener{{Port: 22, Process: "sshd"}},
			[]string{cmdSS},
		},
		{
			"ss succeeds with no listeners and does not fall back",
			map[string]reply{cmdSS: {out: ""}},
			[]forwarding.Listener{},
			[]string{cmdSS},
		},
		{
			"ss fails, netstat succeeds",
			map[string]reply{cmdSS: {err: errSS}, cmdNetstat: {out: netstatOut}},
			[]forwarding.Listener{{Port: 8080, Process: "node"}},
			[]string{cmdSS, cmdNetstat},
		},
		{
			"ss and netstat fail, lsof succeeds",
			map[string]reply{cmdSS: {err: errSS}, cmdNetstat: {err: errNetstat}, cmdLsof: {out: lsofOut}},
			[]forwarding.Listener{{Port: 5432, Process: "postgres"}},
			[]string{cmdSS, cmdNetstat, cmdLsof},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := &fakeRunner{replies: tc.replies}
			got, err := discovery.NewScanner(r).Scan(context.Background(), "prod")
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Scan = %v, want %v", got, tc.want)
			}
			if cmds := r.commands(); !slices.Equal(cmds, tc.wantCommands) {
				t.Fatalf("commands = %v, want %v", cmds, tc.wantCommands)
			}
		})
	}

	t.Run("all fail joins every error", func(t *testing.T) {
		t.Parallel()
		r := &fakeRunner{replies: map[string]reply{
			cmdSS:      {err: errSS},
			cmdNetstat: {err: errNetstat},
			cmdLsof:    {err: errLsof},
		}}
		got, err := discovery.NewScanner(r).Scan(context.Background(), "prod")
		if err == nil {
			t.Fatalf("Scan = %v, want error", got)
		}
		if got != nil {
			t.Fatalf("Scan listeners = %v, want nil on error", got)
		}
		for _, want := range []error{errSS, errNetstat, errLsof} {
			if !errors.Is(err, want) {
				t.Errorf("error %v does not wrap %v", err, want)
			}
		}
		if cmds := r.commands(); !slices.Equal(cmds, []string{cmdSS, cmdNetstat, cmdLsof}) {
			t.Fatalf("commands = %v, want all three in order", cmds)
		}
	})
}

func TestScannerContextCancelled(t *testing.T) {
	t.Parallel()

	t.Run("already cancelled runs nothing", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r := &fakeRunner{replies: map[string]reply{cmdSS: {out: ssOut}}}
		got, err := discovery.NewScanner(r).Scan(ctx, "prod")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Scan error = %v, want context.Canceled", err)
		}
		if got != nil {
			t.Fatalf("Scan listeners = %v, want nil", got)
		}
		if cmds := r.commands(); len(cmds) != 0 {
			t.Fatalf("commands = %v, want none", cmds)
		}
	})

	t.Run("cancelled mid-chain stops falling back", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		errSS := errors.New("ss interrupted")
		r := &fakeRunner{
			replies: map[string]reply{cmdSS: {err: errSS}, cmdNetstat: {out: netstatOut}},
			onRun: func(cmd string) {
				if cmd == cmdSS {
					cancel()
				}
			},
		}
		_, err := discovery.NewScanner(r).Scan(ctx, "prod")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Scan error = %v, want context.Canceled", err)
		}
		if !errors.Is(err, errSS) {
			t.Fatalf("Scan error = %v, want it to keep the ss error", err)
		}
		if cmds := r.commands(); !slices.Equal(cmds, []string{cmdSS}) {
			t.Fatalf("commands = %v, want only ss", cmds)
		}
	})
}
