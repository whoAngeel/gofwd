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
		targets, expandErrs := expandTargets(book, h, rawTargets)
		errs = append(errs, expandErrs...)
		for _, t := range targets {
			res, err := u.openOne(ctx, book, h, t)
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

// expandTargets parses the raw targets of host h, replacing each "@profile"
// token with the profile's ports. A port given as a plain target wins over the
// same port coming from a profile (so "8080=web" overrides the profile's bare
// 8080), and a port reached through several profiles is opened once. Parse and
// lookup failures are returned and do not stop the remaining targets.
func expandTargets(book *forwarding.Book, h forwarding.Host, raws []string) ([]forwarding.Target, []error) {
	type item struct {
		target      forwarding.Target
		fromProfile bool
	}
	var (
		items      []item
		errs       []error
		plainPorts = make(map[forwarding.Port]struct{})
	)
	for _, raw := range raws {
		name, isRef, err := forwarding.ParseProfileRef(raw)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if isRef {
			ports, ok := book.Profile(h, name)
			if !ok {
				errs = append(errs, fmt.Errorf("profile %q on host %s: %w", string(name), h, forwarding.ErrUnknownProfile))
				continue
			}
			for _, p := range ports {
				items = append(items, item{target: forwarding.Target{Port: p}, fromProfile: true})
			}
			continue
		}
		t, err := forwarding.ParseTarget(raw)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if t.Port != 0 {
			plainPorts[t.Port] = struct{}{}
		}
		items = append(items, item{target: t})
	}

	seen := make(map[forwarding.Port]struct{})
	targets := make([]forwarding.Target, 0, len(items))
	for _, it := range items {
		if it.fromProfile {
			p := it.target.Port
			if _, dup := plainPorts[p]; dup {
				continue
			}
			if _, dup := seen[p]; dup {
				continue
			}
			seen[p] = struct{}{}
		}
		targets = append(targets, it.target)
	}
	return targets, errs
}

// openOne brings one target up. It may return both a result and an error
// (e.g. the forward is up but setting an alias failed).
func (u *Up) openOne(ctx context.Context, book *forwarding.Book, h forwarding.Host, t forwarding.Target) (*UpResult, error) {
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
