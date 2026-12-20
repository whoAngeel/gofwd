package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Alias renames the alias of a known mapping.
type Alias struct {
	store ports.StateStore
}

// NewAlias builds the Alias use case.
func NewAlias(s ports.StateStore) *Alias { return &Alias{store: s} }

// Execute resolves target (alias, host:alias or host:port) and sets its alias.
func (a *Alias) Execute(ctx context.Context, target string, alias forwarding.Alias) (forwarding.PortMapping, error) {
	var out forwarding.PortMapping
	err := a.store.Update(ctx, func(book *forwarding.Book) error {
		key, err := book.ResolveAny(target)
		if err != nil {
			return err
		}
		if err := book.SetAlias(key, alias); err != nil {
			return err
		}
		out, _ = book.Mapping(key)
		return nil
	})
	if err != nil {
		return forwarding.PortMapping{}, fmt.Errorf("aliasing %s: %w", target, err)
	}
	return out, nil
}
