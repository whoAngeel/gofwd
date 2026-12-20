package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// List reports the status of forwards.
type List struct {
	store    ports.StateStore
	tunneler ports.Tunneler
	prober   ports.PortProber
}

// NewList builds the List use case.
func NewList(s ports.StateStore, t ports.Tunneler, p ports.PortProber) *List {
	return &List{store: s, tunneler: t, prober: p}
}

// Execute returns every active mapping with its observed status. When all is
// true it also returns the remembered mappings that are not active, with
// StatusDown. Results are sorted by host then remote port.
func (l *List) Execute(ctx context.Context, all bool) ([]forwarding.Tunnel, error) {
	book, err := l.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	mappings := book.Active()
	if all {
		mappings = book.Mappings()
	}
	alive := make(map[forwarding.Host]bool)
	var out []forwarding.Tunnel
	for _, m := range mappings {
		if !book.IsActive(m.Key()) {
			out = append(out, forwarding.Tunnel{PortMapping: m, Status: forwarding.StatusDown})
			continue
		}
		a, cached := alive[m.Host]
		if !cached {
			a, err = l.tunneler.Alive(ctx, m.Host)
			if err != nil {
				return nil, fmt.Errorf("checking %s: %w", m.Host, err)
			}
			alive[m.Host] = a
		}
		out = append(out, forwarding.Tunnel{PortMapping: m, Status: detectStatus(ctx, l.prober, a, m.Local)})
	}
	return out, nil
}
