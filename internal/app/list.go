package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// List reports the status of active forwards.
type List struct {
	store    ports.StateStore
	tunneler ports.Tunneler
	prober   ports.PortProber
}

// NewList builds the List use case.
func NewList(s ports.StateStore, t ports.Tunneler, p ports.PortProber) *List {
	return &List{store: s, tunneler: t, prober: p}
}

// Execute returns every active mapping with its observed status.
func (l *List) Execute(ctx context.Context) ([]forwarding.Tunnel, error) {
	book, err := l.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	alive := make(map[forwarding.Host]bool)
	var out []forwarding.Tunnel
	for _, m := range book.Active() {
		a, cached := alive[m.Host]
		if !cached {
			a, err = l.tunneler.Alive(ctx, m.Host)
			if err != nil {
				return nil, fmt.Errorf("checking %s: %w", m.Host, err)
			}
			alive[m.Host] = a
		}
		status := forwarding.StatusStale
		if a && !l.prober.IsFree(ctx, m.Local) {
			status = forwarding.StatusUp
		}
		out = append(out, forwarding.Tunnel{PortMapping: m, Status: status})
	}
	return out, nil
}
