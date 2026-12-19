package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// ScanEntry is a remote listener, with its mapping when already known.
type ScanEntry struct {
	Listener forwarding.Listener
	Mapping  *forwarding.PortMapping
}

// Scan lists remote listeners annotated with known mappings.
type Scan struct {
	scanner ports.RemoteScanner
	store   ports.StateStore
}

// NewScan builds the Scan use case.
func NewScan(sc ports.RemoteScanner, st ports.StateStore) *Scan {
	return &Scan{scanner: sc, store: st}
}

// Execute scans host h.
func (s *Scan) Execute(ctx context.Context, h forwarding.Host) ([]ScanEntry, error) {
	if err := h.Validate(); err != nil {
		return nil, fmt.Errorf("validating host: %w", err)
	}
	listeners, err := s.scanner.Scan(ctx, h)
	if err != nil {
		return nil, fmt.Errorf("scanning %s: %w", h, err)
	}
	book, err := s.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	out := make([]ScanEntry, 0, len(listeners))
	for _, l := range listeners {
		e := ScanEntry{Listener: l}
		if m, ok := book.Mapping(forwarding.Key{Host: h, Remote: l.Port}); ok {
			e.Mapping = &m
		}
		out = append(out, e)
	}
	return out, nil
}
