// Package app holds the use cases. It depends only on forwarding and ports.
package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// UpResult describes the outcome of bringing one target up.
type UpResult struct {
	Mapping       forwarding.PortMapping
	Reassigned    bool
	PreviousLocal forwarding.Port
	AlreadyActive bool
	// Fallback is true when a new mapping got a local port different from
	// its remote port because that port was busy or reserved by another
	// mapping.
	Fallback bool
}

// Up opens forwards for a host.
type Up struct {
	store    ports.StateStore
	tunneler ports.Tunneler
	prober   ports.PortProber
}

// NewUp builds the Up use case.
func NewUp(s ports.StateStore, t ports.Tunneler, p ports.PortProber) *Up {
	return &Up{store: s, tunneler: t, prober: p}
}

// Execute opens a forward for each raw target on host h. Per-target failures
// are collected and do not stop the remaining targets. A TOCTOU gap between
// probing a local port and binding it is accepted; the ssh forward error
// surfaces it.
func (u *Up) Execute(ctx context.Context, h forwarding.Host, rawTargets []string) ([]UpResult, error) {
	if err := h.Validate(); err != nil {
		return nil, fmt.Errorf("validating host: %w", err)
	}
	if len(rawTargets) == 0 {
		return nil, forwarding.ErrNoTargets
	}

	var (
		results []UpResult
		errs    []error
	)
	updateErr := u.store.Update(ctx, func(book *forwarding.Book) error {
		for _, raw := range rawTargets {
			res, err := u.openOne(ctx, book, h, raw)
			if err != nil {
				errs = append(errs, err)
			}
			if res != nil {
				results = append(results, *res)
			}
		}
		return nil
	})
	if updateErr != nil {
		errs = append(errs, fmt.Errorf("updating state: %w", updateErr))
	}
	return results, errors.Join(errs...)
}

// openOne brings one raw target up. It may return both a result and an error
// (e.g. the forward is up but setting an alias failed).
func (u *Up) openOne(ctx context.Context, book *forwarding.Book, h forwarding.Host, raw string) (*UpResult, error) {
	t, err := forwarding.ParseTarget(raw)
	if err != nil {
		return nil, err
	}
	key, err := book.Resolve(h, t)
	if err != nil {
		return nil, err
	}

	if book.IsActive(key) {
		alive, err := u.tunneler.Alive(ctx, h)
		if err != nil {
			return nil, fmt.Errorf("checking %s: %w", h, err)
		}
		if alive {
			var aliasErr error
			if t.Alias != "" {
				aliasErr = book.SetAlias(key, t.Alias)
			}
			m, _ := book.Mapping(key)
			return &UpResult{Mapping: m, AlreadyActive: true}, aliasErr
		}
	}

	existing, hasExisting := book.Mapping(key)
	local, err := chooseLocal(ctx, u.prober, book, key, existing, hasExisting)
	if err != nil {
		return nil, fmt.Errorf("choosing local port for %s: %w", key, err)
	}

	alias := existing.Alias
	if t.Alias != "" {
		alias = t.Alias
	}
	m := forwarding.PortMapping{Host: key.Host, Remote: key.Remote, Local: local, Alias: alias}
	if err := u.tunneler.Forward(ctx, m); err != nil {
		return nil, fmt.Errorf("forwarding %s: %w", key, err)
	}

	if err := book.Assign(key, local); err != nil {
		return nil, err
	}
	var aliasErr error
	if t.Alias != "" {
		aliasErr = book.SetAlias(key, t.Alias)
	}
	book.MarkActive(key)

	res := &UpResult{}
	res.Mapping, _ = book.Mapping(key)
	if hasExisting && existing.Local != local {
		res.Reassigned = true
		res.PreviousLocal = existing.Local
	}
	if !hasExisting && local != key.Remote {
		res.Fallback = true
	}
	return res, aliasErr
}
