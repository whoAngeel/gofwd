package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// chooseLocal picks the local port for key: the remembered one when still
// free, else the first free candidate not held by another mapping, else an
// OS-assigned port.
func chooseLocal(ctx context.Context, prober ports.PortProber, book *forwarding.Book,
	key forwarding.Key, existing forwarding.PortMapping, hasExisting bool) (forwarding.Port, error) {
	if hasExisting && prober.IsFree(ctx, existing.Local) {
		return existing.Local, nil
	}
	for _, p := range forwarding.Candidates(key.Remote) {
		if book.HostLocalInUse(p, key) || !prober.IsFree(ctx, p) {
			continue
		}
		return p, nil
	}
	p, err := prober.AnyFree(ctx)
	if err != nil {
		return 0, fmt.Errorf("finding a free port: %w", err)
	}
	return p, nil
}

// detectStatus reports StatusUp when the host's master is alive and the local
// port is bound, else StatusStale.
func detectStatus(ctx context.Context, prober ports.PortProber, alive bool, local forwarding.Port) forwarding.Status {
	if alive && !prober.IsFree(ctx, local) {
		return forwarding.StatusUp
	}
	return forwarding.StatusStale
}
