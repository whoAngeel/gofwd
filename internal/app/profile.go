package app

import (
	"context"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// ProfileSave stores a named set of remote ports for a host.
type ProfileSave struct {
	store  ports.StateStore
	prober ports.PortProber
}

// NewProfileSave builds the ProfileSave use case.
func NewProfileSave(s ports.StateStore, p ports.PortProber) *ProfileSave {
	return &ProfileSave{store: s, prober: p}
}

// Execute saves the profile name on host h, replacing any profile with that
// name. Targets use the same syntax as up (port, alias, port=alias) but no
// tunnel is opened.
//
// A bare port is only recorded in the profile. An alias must already name a
// mapping on h. port=alias also names the port: a mapping that does not exist
// yet is created with a local port chosen like up does, so the alias can be
// stored. The whole save is atomic: any error leaves the state untouched.
func (p *ProfileSave) Execute(ctx context.Context, h forwarding.Host, name forwarding.Profile,
	rawTargets []string) (forwarding.ProfileEntry, error) {
	if err := h.Validate(); err != nil {
		return forwarding.ProfileEntry{}, fmt.Errorf("validating host: %w", err)
	}
	if err := name.Validate(); err != nil {
		return forwarding.ProfileEntry{}, fmt.Errorf("validating profile: %w", err)
	}
	if len(rawTargets) == 0 {
		return forwarding.ProfileEntry{}, forwarding.ErrNoTargets
	}

	var out forwarding.ProfileEntry
	err := p.store.Update(ctx, func(book *forwarding.Book) error {
		remotes := make([]forwarding.Port, 0, len(rawTargets))
		for _, raw := range rawTargets {
			t, err := forwarding.ParseTarget(raw)
			if err != nil {
				return err
			}
			key, err := book.Resolve(h, t)
			if err != nil {
				return err
			}
			if t.Port != 0 && t.Alias != "" {
				if err := p.nameKey(ctx, book, key, t.Alias); err != nil {
					return err
				}
			}
			remotes = append(remotes, key.Remote)
		}
		if err := book.SaveProfile(h, name, remotes); err != nil {
			return err
		}
		out.Host, out.Name = h, name
		out.Ports, _ = book.Profile(h, name)
		return nil
	})
	if err != nil {
		return forwarding.ProfileEntry{}, fmt.Errorf("saving profile %q on %s: %w", string(name), h, err)
	}
	return out, nil
}

// nameKey sets the alias of key, first creating its mapping when unknown.
func (p *ProfileSave) nameKey(ctx context.Context, book *forwarding.Book, key forwarding.Key, a forwarding.Alias) error {
	if _, ok := book.Mapping(key); !ok {
		local, err := chooseLocal(ctx, p.prober, book, key, forwarding.PortMapping{}, false)
		if err != nil {
			return fmt.Errorf("choosing local port for %s: %w", key, err)
		}
		if err := book.Assign(key, local); err != nil {
			return err
		}
	}
	return book.SetAlias(key, a)
}

// ProfileList reports saved profiles.
type ProfileList struct {
	store ports.StateStore
}

// NewProfileList builds the ProfileList use case.
func NewProfileList(s ports.StateStore) *ProfileList { return &ProfileList{store: s} }

// Execute returns the saved profiles sorted by host then name. A non-empty
// host restricts the result to that host.
func (l *ProfileList) Execute(ctx context.Context, h forwarding.Host) ([]forwarding.ProfileEntry, error) {
	if h != "" {
		if err := h.Validate(); err != nil {
			return nil, fmt.Errorf("validating host: %w", err)
		}
	}
	book, err := l.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	all := book.Profiles()
	if h == "" {
		return all, nil
	}
	var out []forwarding.ProfileEntry
	for _, e := range all {
		if e.Host == h {
			out = append(out, e)
		}
	}
	return out, nil
}

// ProfileRemove deletes a saved profile.
type ProfileRemove struct {
	store ports.StateStore
}

// NewProfileRemove builds the ProfileRemove use case.
func NewProfileRemove(s ports.StateStore) *ProfileRemove { return &ProfileRemove{store: s} }

// Execute removes the profile name from host h. Mappings are left untouched.
func (r *ProfileRemove) Execute(ctx context.Context, h forwarding.Host, name forwarding.Profile) error {
	if err := h.Validate(); err != nil {
		return fmt.Errorf("validating host: %w", err)
	}
	if err := name.Validate(); err != nil {
		return fmt.Errorf("validating profile: %w", err)
	}
	err := r.store.Update(ctx, func(book *forwarding.Book) error {
		return book.RemoveProfile(h, name)
	})
	if err != nil {
		return fmt.Errorf("removing profile %q on %s: %w", string(name), h, err)
	}
	return nil
}
