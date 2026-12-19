// Package netprobe checks local port availability.
package netprobe

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Prober probes ports on 127.0.0.1.
type Prober struct{}

var _ ports.PortProber = Prober{}

// New returns a Prober.
func New() Prober { return Prober{} }

// IsFree reports whether p can be bound on 127.0.0.1.
func (Prober) IsFree(ctx context.Context, p forwarding.Port) bool {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(p)))
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// AnyFree returns a port the OS considers free.
func (Prober) AnyFree(ctx context.Context) (forwarding.Port, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("listening on an OS-assigned port: %w", err)
	}
	addr := l.Addr()
	if err := l.Close(); err != nil {
		return 0, fmt.Errorf("closing probe listener: %w", err)
	}
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address type %T", addr)
	}
	return forwarding.Port(tcp.Port), nil
}
