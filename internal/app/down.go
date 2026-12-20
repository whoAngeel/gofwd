package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Down closes forwards.
type Down struct {
	store    ports.StateStore
	tunneler ports.Tunneler
}

// NewDown builds the Down use case.
func NewDown(s ports.StateStore, t ports.Tunneler) *Down {
	return &Down{store: s, tunneler: t}
}

// profileKeys resolves a "@name" or "host:@name" reference to the keys of the
// profile's ports. isRef is false when raw is not a profile reference.
func profileKeys(book *forwarding.Book, raw string) (keys []forwarding.Key, isRef bool, err error) {
	var (
		h    forwarding.Host
		name forwarding.Profile
	)
	n, ok, err := forwarding.ParseProfileRef(raw)
	switch {
	case ok:
		if err != nil {
			return nil, true, err
		}
		name = n
		if h, err = book.ResolveProfile(name); err != nil {
			return nil, true, err
		}
	default:
		h, name, ok, err = forwarding.ParseHostProfileRef(raw)
		if !ok {
			return nil, false, nil
		}
		if err != nil {
			return nil, true, err
		}
	}
	ports, found := book.Profile(h, name)
	if !found {
		return nil, true, fmt.Errorf("profile %q on host %s: %w", string(name), h, forwarding.ErrUnknownProfile)
	}
	keys = make([]forwarding.Key, 0, len(ports))
	for _, p := range ports {
		keys = append(keys, forwarding.Key{Host: h, Remote: p})
	}
	return keys, true, nil
}

// Execute closes the given targets (aliases, host:port, @profile or
// host:@profile), or every active forward when all is true. It returns the
// mappings that were closed.
func (d *Down) Execute(ctx context.Context, targets []string, all bool) ([]forwarding.PortMapping, error) {
	var (
		errs   []error
		closed []forwarding.PortMapping
	)
	updateErr := d.store.Update(ctx, func(book *forwarding.Book) error {
		var toClose []forwarding.PortMapping
		if all {
			toClose = book.Active()
		} else {
			seen := make(map[forwarding.Key]struct{})
			for _, t := range targets {
				members, isRef, err := profileKeys(book, t)
				if isRef {
					if err != nil {
						errs = append(errs, err)
						continue
					}
					found := false
					for _, key := range members {
						if !book.IsActive(key) {
							continue // members that are not active are skipped silently
						}
						found = true
						if _, dup := seen[key]; dup {
							continue
						}
						seen[key] = struct{}{}
						m, _ := book.Mapping(key)
						toClose = append(toClose, m)
					}
					if !found {
						errs = append(errs, fmt.Errorf("%s not active: %w", t, forwarding.ErrUnknownTarget))
					}
					continue
				}
				key, err := book.ResolveAny(t)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				if !book.IsActive(key) {
					errs = append(errs, fmt.Errorf("%s not active: %w", t, forwarding.ErrUnknownTarget))
					continue
				}
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				m, _ := book.Mapping(key)
				toClose = append(toClose, m)
			}
		}

		alive := make(map[forwarding.Host]bool)
		touched := make(map[forwarding.Host]struct{})
		for _, m := range toClose {
			a, cached := alive[m.Host]
			if !cached {
				var err error
				a, err = d.tunneler.Alive(ctx, m.Host)
				if err != nil {
					errs = append(errs, fmt.Errorf("checking %s: %w", m.Host, err))
					continue
				}
				alive[m.Host] = a
			}
			if a {
				if err := d.tunneler.Cancel(ctx, m); err != nil {
					errs = append(errs, fmt.Errorf("cancelling %s: %w", m.Key(), err))
					continue
				}
			}
			book.MarkInactive(m.Key())
			touched[m.Host] = struct{}{}
			closed = append(closed, m)
		}

		for _, h := range slices.Sorted(maps.Keys(touched)) {
			if alive[h] && len(book.ActiveForHost(h)) == 0 {
				if err := d.tunneler.Shutdown(ctx, h); err != nil {
					errs = append(errs, fmt.Errorf("shutting down %s: %w", h, err))
				}
			}
		}
		return nil
	})
	if updateErr != nil {
		errs = append(errs, fmt.Errorf("updating state: %w", updateErr))
	}
	return closed, errors.Join(errs...)
}
