package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// RestoreResult describes the outcome of restoring one active mapping.
type RestoreResult struct {
	Mapping forwarding.PortMapping
	// Before is the status observed before any action.
	Before forwarding.Status
	// Restored is true when the forward was re-established.
	Restored bool
	// Reassigned is true when the local port changed because another process
	// took it.
	Reassigned    bool
	PreviousLocal forwarding.Port
}

// Restore re-establishes active forwards that are no longer working.
type Restore struct {
	store    ports.StateStore
	tunneler ports.Tunneler
	prober   ports.PortProber
}

// NewRestore builds the Restore use case.
func NewRestore(s ports.StateStore, t ports.Tunneler, p ports.PortProber) *Restore {
	return &Restore{store: s, tunneler: t, prober: p}
}

// Execute restores the active mappings of the given hosts, or of every host
// when hosts is empty. Healthy tunnels are reported but left untouched.
// Per-mapping failures are collected and do not stop the remaining ones.
func (r *Restore) Execute(ctx context.Context, hosts []forwarding.Host) ([]RestoreResult, error) {
	selected := make(map[forwarding.Host]struct{}, len(hosts))
	for _, h := range hosts {
		if err := h.Validate(); err != nil {
			return nil, fmt.Errorf("validating host: %w", err)
		}
		selected[h] = struct{}{}
	}

	var (
		results []RestoreResult
		errs    []error
	)
	updateErr := r.store.Update(ctx, func(book *forwarding.Book) error {
		alive := make(map[forwarding.Host]bool)
		for _, m := range book.Active() {
			if _, ok := selected[m.Host]; len(selected) > 0 && !ok {
				continue
			}
			a, cached := alive[m.Host]
			if !cached {
				var err error
				a, err = r.tunneler.Alive(ctx, m.Host)
				if err != nil {
					errs = append(errs, fmt.Errorf("checking %s: %w", m.Host, err))
					continue
				}
				alive[m.Host] = a
			}

			before := detectStatus(ctx, r.prober, a, m.Local)
			if before == forwarding.StatusUp {
				results = append(results, RestoreResult{Mapping: m, Before: before})
				continue
			}

			res := RestoreResult{Mapping: m, Before: before}
			key := m.Key()
			if !r.prober.IsFree(ctx, m.Local) {
				// Another process took the local port; pick a new one.
				local, err := chooseLocal(ctx, r.prober, book, key, m, true)
				if err != nil {
					errs = append(errs, fmt.Errorf("choosing local port for %s: %w", key, err))
					continue
				}
				res.Reassigned = true
				res.PreviousLocal = m.Local
				res.Mapping.Local = local
			}
			if err := r.tunneler.Forward(ctx, res.Mapping); err != nil {
				errs = append(errs, fmt.Errorf("restoring %s: %w", key, err))
				continue
			}
			alive[m.Host] = true
			if err := book.Assign(key, res.Mapping.Local); err != nil {
				errs = append(errs, err)
				continue
			}
			res.Restored = true
			results = append(results, res)
		}
		return nil
	})
	if updateErr != nil {
		errs = append(errs, fmt.Errorf("updating state: %w", updateErr))
	}
	return results, errors.Join(errs...)
}
