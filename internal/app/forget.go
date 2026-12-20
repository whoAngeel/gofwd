package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Forget removes a mapping from the state.
type Forget struct {
	store    ports.StateStore
	tunneler ports.Tunneler
}

// NewForget builds the Forget use case.
func NewForget(s ports.StateStore, t ports.Tunneler) *Forget {
	return &Forget{store: s, tunneler: t}
}

// Execute resolves target and removes its mapping. An active mapping is only
// removed with force, which closes its forward first.
func (f *Forget) Execute(ctx context.Context, target string, force bool) (forwarding.PortMapping, error) {
	var (
		out         forwarding.PortMapping
		shutdownErr error
	)
	err := f.store.Update(ctx, func(book *forwarding.Book) error {
		key, err := book.ResolveAny(target)
		if err != nil {
			return err
		}
		m, _ := book.Mapping(key)

		if book.IsActive(key) {
			if !force {
				return fmt.Errorf("%s: %w (use --force)", key, forwarding.ErrActive)
			}
			alive, err := f.tunneler.Alive(ctx, key.Host)
			if err != nil {
				return fmt.Errorf("checking %s: %w", key.Host, err)
			}
			if alive {
				if err := f.tunneler.Cancel(ctx, m); err != nil {
					return fmt.Errorf("cancelling %s: %w", key, err)
				}
			}
			book.MarkInactive(key)
			if alive && len(book.ActiveForHost(key.Host)) == 0 {
				// Non-fatal: the forward is already cancelled, and a leftover
				// master is harmless. Still forget the mapping.
				if err := f.tunneler.Shutdown(ctx, key.Host); err != nil {
					shutdownErr = fmt.Errorf("shutting down %s: %w", key.Host, err)
				}
			}
		}
		book.Remove(key)
		out = m
		return nil
	})
	if err != nil {
		return forwarding.PortMapping{}, fmt.Errorf("forgetting %s: %w", target, err)
	}
	return out, shutdownErr
}
