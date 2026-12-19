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
	book, err := u.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}

	var (
		results []UpResult
		errs    []error
		changed bool
	)
	for _, raw := range rawTargets {
		t, err := forwarding.ParseTarget(raw)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		key, err := book.Resolve(h, t)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		if book.IsActive(key) {
			alive, err := u.tunneler.Alive(ctx, h)
			if err != nil {
				errs = append(errs, fmt.Errorf("checking %s: %w", h, err))
				continue
			}
			if alive {
				if t.Alias != "" {
					if err := book.SetAlias(key, t.Alias); err != nil {
						errs = append(errs, err)
					} else {
						changed = true
					}
				}
				m, _ := book.Mapping(key)
				results = append(results, UpResult{Mapping: m, AlreadyActive: true})
				continue
			}
		}

		existing, hasExisting := book.Mapping(key)
		local, err := u.chooseLocal(ctx, book, key, existing, hasExisting)
		if err != nil {
			errs = append(errs, fmt.Errorf("choosing local port for %s: %w", key, err))
			continue
		}

		alias := existing.Alias
		if t.Alias != "" {
			alias = t.Alias
		}
		m := forwarding.PortMapping{Host: key.Host, Remote: key.Remote, Local: local, Alias: alias}
		if err := u.tunneler.Forward(ctx, m); err != nil {
			errs = append(errs, fmt.Errorf("forwarding %s: %w", key, err))
			continue
		}

		changed = true
		if err := book.Assign(key, local); err != nil {
			errs = append(errs, err)
			continue
		}
		if t.Alias != "" {
			if err := book.SetAlias(key, t.Alias); err != nil {
				errs = append(errs, err)
			}
		}
		book.MarkActive(key)

		res := UpResult{}
		res.Mapping, _ = book.Mapping(key)
		if hasExisting && existing.Local != local {
			res.Reassigned = true
			res.PreviousLocal = existing.Local
		}
		if !hasExisting && local != key.Remote {
			res.Fallback = true
		}
		results = append(results, res)
	}

	if changed {
		if err := u.store.Save(ctx, book); err != nil {
			errs = append(errs, fmt.Errorf("saving state: %w", err))
		}
	}
	return results, errors.Join(errs...)
}

func (u *Up) chooseLocal(ctx context.Context, book *forwarding.Book, key forwarding.Key,
	existing forwarding.PortMapping, hasExisting bool) (forwarding.Port, error) {
	if hasExisting && u.prober.IsFree(ctx, existing.Local) {
		return existing.Local, nil
	}
	for _, p := range forwarding.Candidates(key.Remote) {
		if book.HostLocalInUse(p, key) || !u.prober.IsFree(ctx, p) {
			continue
		}
		return p, nil
	}
	p, err := u.prober.AnyFree(ctx)
	if err != nil {
		return 0, fmt.Errorf("finding a free port: %w", err)
	}
	return p, nil
}
