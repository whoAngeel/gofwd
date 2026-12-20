package forwarding

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Entry is the persisted part of a mapping.
type Entry struct {
	Local Port
	Alias Alias
}

// Book is the aggregate of known mappings and which of them are active.
type Book struct {
	entries  map[Key]Entry
	active   map[Key]struct{}
	profiles map[Host]map[Profile][]Port
}

// NewBook returns an empty book.
func NewBook() *Book {
	return &Book{
		entries:  make(map[Key]Entry),
		active:   make(map[Key]struct{}),
		profiles: make(map[Host]map[Profile][]Port),
	}
}

// ProfileEntry is a saved profile: a named set of remote ports on a host.
type ProfileEntry struct {
	Host  Host
	Name  Profile
	Ports []Port
}

// SaveProfile stores the remote ports of a profile on host, replacing any
// profile with the same name. Ports are validated, sorted and deduplicated.
func (b *Book) SaveProfile(h Host, name Profile, ports []Port) error {
	if err := h.Validate(); err != nil {
		return fmt.Errorf("saving profile %q: %w", string(name), err)
	}
	if err := name.Validate(); err != nil {
		return fmt.Errorf("saving profile on %s: %w", h, err)
	}
	if len(ports) == 0 {
		return fmt.Errorf("saving profile %q on %s: %w", string(name), h, ErrNoTargets)
	}
	for _, p := range ports {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("saving profile %q on %s: %w", string(name), h, err)
		}
	}
	sorted := slices.Clone(ports)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	if b.profiles[h] == nil {
		b.profiles[h] = make(map[Profile][]Port)
	}
	b.profiles[h][name] = sorted
	return nil
}

// Profile returns a copy of the sorted ports of the profile, if it exists.
func (b *Book) Profile(h Host, name Profile) ([]Port, bool) {
	ports, ok := b.profiles[h][name]
	if !ok {
		return nil, false
	}
	return slices.Clone(ports), true
}

// RemoveProfile deletes a profile; ErrUnknownProfile when it does not exist.
func (b *Book) RemoveProfile(h Host, name Profile) error {
	if _, ok := b.profiles[h][name]; !ok {
		return fmt.Errorf("profile %q on host %s: %w", string(name), h, ErrUnknownProfile)
	}
	delete(b.profiles[h], name)
	if len(b.profiles[h]) == 0 {
		delete(b.profiles, h)
	}
	return nil
}

// Profiles returns every profile sorted by host then name.
func (b *Book) Profiles() []ProfileEntry {
	var out []ProfileEntry
	for h, byName := range b.profiles {
		for name, ports := range byName {
			out = append(out, ProfileEntry{Host: h, Name: name, Ports: slices.Clone(ports)})
		}
	}
	slices.SortFunc(out, func(a, c ProfileEntry) int {
		return cmp.Or(cmp.Compare(a.Host, c.Host), cmp.Compare(a.Name, c.Name))
	})
	return out
}

// ResolveProfile finds the host that holds a profile called name. It returns
// ErrUnknownProfile when none does and ErrAmbiguousProfile when several hosts do.
func (b *Book) ResolveProfile(name Profile) (Host, error) {
	var hosts []string
	for h, byName := range b.profiles {
		if _, ok := byName[name]; ok {
			hosts = append(hosts, string(h))
		}
	}
	switch len(hosts) {
	case 0:
		return "", fmt.Errorf("profile %q: %w", string(name), ErrUnknownProfile)
	case 1:
		return Host(hosts[0]), nil
	}
	slices.Sort(hosts)
	return "", fmt.Errorf("profile %q exists on %s; use host:@%s: %w",
		string(name), strings.Join(hosts, ", "), string(name), ErrAmbiguousProfile)
}

// Mapping returns the mapping for k, if known.
func (b *Book) Mapping(k Key) (PortMapping, bool) {
	e, ok := b.entries[k]
	if !ok {
		return PortMapping{}, false
	}
	return PortMapping{Host: k.Host, Remote: k.Remote, Local: e.Local, Alias: e.Alias}, true
}

// Assign sets or updates the local port of k, keeping any alias.
func (b *Book) Assign(k Key, local Port) error {
	if err := k.Host.Validate(); err != nil {
		return fmt.Errorf("assigning %s: %w", k, err)
	}
	if err := k.Remote.Validate(); err != nil {
		return fmt.Errorf("assigning %s: %w", k, err)
	}
	if err := local.Validate(); err != nil {
		return fmt.Errorf("assigning %s: %w", k, err)
	}
	e := b.entries[k]
	e.Local = local
	b.entries[k] = e
	return nil
}

// SetAlias sets the alias of an existing entry. Aliases are unique per host:
// the same alias may exist on different hosts.
func (b *Book) SetAlias(k Key, a Alias) error {
	if err := a.Validate(); err != nil {
		return fmt.Errorf("setting alias on %s: %w", k, err)
	}
	e, ok := b.entries[k]
	if !ok {
		return fmt.Errorf("setting alias on %s: %w", k, ErrUnknownTarget)
	}
	for other, oe := range b.entries {
		if other != k && other.Host == k.Host && oe.Alias == a {
			return fmt.Errorf("alias %q is held by %s: %w", string(a), other, ErrAliasTaken)
		}
	}
	e.Alias = a
	b.entries[k] = e
	return nil
}

// Resolve turns a target into a key for host h. A port target needs no
// existing entry; an alias target is looked up among h's entries.
func (b *Book) Resolve(h Host, t Target) (Key, error) {
	if t.Port != 0 {
		return Key{Host: h, Remote: t.Port}, nil
	}
	if t.Alias != "" {
		for k, e := range b.entries {
			if k.Host == h && e.Alias == t.Alias {
				return k, nil
			}
		}
		return Key{}, fmt.Errorf("alias %q on host %s: %w", string(t.Alias), h, ErrUnknownTarget)
	}
	return Key{}, fmt.Errorf("empty target: %w", ErrUnknownTarget)
}

// ResolveAny resolves s, which is one of:
//   - "host:port": an existing entry;
//   - "host:alias": the entry holding that alias on host;
//   - "alias": looked up across all hosts; it must match exactly one entry,
//     otherwise ErrUnknownTarget (none) or ErrAmbiguousAlias (several hosts).
func (b *Book) ResolveAny(s string) (Key, error) {
	if i := strings.LastIndex(s, ":"); i >= 0 {
		if _, err := strconv.Atoi(s[i+1:]); err == nil {
			k, err := ParseKey(s)
			if err != nil {
				return Key{}, err
			}
			if _, ok := b.entries[k]; !ok {
				return Key{}, fmt.Errorf("%s: %w", k, ErrUnknownTarget)
			}
			return k, nil
		}
		h := Host(s[:i])
		if err := h.Validate(); err != nil {
			return Key{}, fmt.Errorf("target %q: %w", s, err)
		}
		a := Alias(s[i+1:])
		if err := a.Validate(); err != nil {
			return Key{}, fmt.Errorf("target %q: %w", s, err)
		}
		return b.Resolve(h, Target{Alias: a})
	}
	a := Alias(s)
	if err := a.Validate(); err != nil {
		return Key{}, fmt.Errorf("target %q: %w", s, err)
	}
	var matches []Key
	for k, e := range b.entries {
		if e.Alias == a {
			matches = append(matches, k)
		}
	}
	switch len(matches) {
	case 0:
		return Key{}, fmt.Errorf("alias %q: %w", s, ErrUnknownTarget)
	case 1:
		return matches[0], nil
	}
	hosts := make([]string, 0, len(matches))
	for _, k := range matches {
		hosts = append(hosts, string(k.Host))
	}
	slices.Sort(hosts)
	return Key{}, fmt.Errorf("alias %q exists on %s; use host:alias: %w",
		s, strings.Join(hosts, ", "), ErrAmbiguousAlias)
}

// MarkActive flags k as active. Keys without an entry are ignored.
func (b *Book) MarkActive(k Key) {
	if _, ok := b.entries[k]; ok {
		b.active[k] = struct{}{}
	}
}

// MarkInactive clears the active flag of k.
func (b *Book) MarkInactive(k Key) { delete(b.active, k) }

// Remove deletes the entry of k together with its active flag. It is a no-op
// when k is unknown.
func (b *Book) Remove(k Key) {
	delete(b.entries, k)
	delete(b.active, k)
}

// IsActive reports whether k is active.
func (b *Book) IsActive(k Key) bool {
	_, ok := b.active[k]
	return ok
}

// Active returns all active mappings sorted by host then remote port.
func (b *Book) Active() []PortMapping {
	return b.collect(func(k Key) bool { return b.IsActive(k) })
}

// ActiveForHost returns the active mappings of h, sorted.
func (b *Book) ActiveForHost(h Host) []PortMapping {
	return b.collect(func(k Key) bool { return k.Host == h && b.IsActive(k) })
}

// Mappings returns all known mappings, sorted.
func (b *Book) Mappings() []PortMapping {
	return b.collect(func(Key) bool { return true })
}

func (b *Book) collect(keep func(Key) bool) []PortMapping {
	keys := make([]Key, 0, len(b.entries))
	for k := range b.entries {
		if keep(k) {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, compareKeys)
	out := make([]PortMapping, 0, len(keys))
	for _, k := range keys {
		m, _ := b.Mapping(k)
		out = append(out, m)
	}
	return out
}

// HostLocalInUse reports whether an entry other than except already holds
// the local port.
func (b *Book) HostLocalInUse(local Port, except Key) bool {
	for k, e := range b.entries {
		if k != except && e.Local == local {
			return true
		}
	}
	return false
}

// Snapshot is a plain-data view of a Book, used for persistence.
type Snapshot struct {
	Entries  map[Key]Entry
	Active   []Key
	Profiles map[Host]map[Profile][]Port
}

// Snapshot returns a copy of the book's state with sorted active keys and
// deep-copied profiles.
func (b *Book) Snapshot() Snapshot {
	s := Snapshot{
		Entries:  make(map[Key]Entry, len(b.entries)),
		Active:   make([]Key, 0, len(b.active)),
		Profiles: make(map[Host]map[Profile][]Port, len(b.profiles)),
	}
	for k, e := range b.entries {
		s.Entries[k] = e
	}
	for h, byName := range b.profiles {
		cp := make(map[Profile][]Port, len(byName))
		for name, ports := range byName {
			cp[name] = slices.Clone(ports)
		}
		s.Profiles[h] = cp
	}
	for k := range b.active {
		s.Active = append(s.Active, k)
	}
	slices.SortFunc(s.Active, compareKeys)
	return s
}

// Equal reports whether two snapshots hold the same entries, active keys and
// profiles. Active keys and profile ports are compared in order; Snapshot
// always returns them sorted.
func (s Snapshot) Equal(o Snapshot) bool {
	return maps.Equal(s.Entries, o.Entries) &&
		slices.Equal(s.Active, o.Active) &&
		maps.EqualFunc(s.Profiles, o.Profiles, func(a, c map[Profile][]Port) bool {
			return maps.EqualFunc(a, c, func(x, y []Port) bool { return slices.Equal(x, y) })
		})
}

// RestoreBook rebuilds a Book from a snapshot, validating everything.
func RestoreBook(s Snapshot) (*Book, error) {
	b := NewBook()
	type hostAlias struct {
		host  Host
		alias Alias
	}
	aliases := make(map[hostAlias]Key)
	for k, e := range s.Entries {
		if err := b.Assign(k, e.Local); err != nil {
			return nil, fmt.Errorf("restoring book: %w", err)
		}
		if e.Alias == "" {
			continue
		}
		if err := e.Alias.Validate(); err != nil {
			return nil, fmt.Errorf("restoring book: entry %s: %w", k, err)
		}
		ha := hostAlias{host: k.Host, alias: e.Alias}
		if other, dup := aliases[ha]; dup {
			return nil, fmt.Errorf("restoring book: alias %q used by %s and %s: %w",
				string(e.Alias), other, k, ErrAliasTaken)
		}
		aliases[ha] = k
		b.entries[k] = e
	}
	for _, k := range s.Active {
		if _, ok := b.entries[k]; !ok {
			return nil, fmt.Errorf("restoring book: active key %s has no entry: %w", k, ErrUnknownTarget)
		}
		b.active[k] = struct{}{}
	}
	for h, byName := range s.Profiles {
		for name, ports := range byName {
			if err := b.SaveProfile(h, name, ports); err != nil {
				return nil, fmt.Errorf("restoring book: %w", err)
			}
		}
	}
	return b, nil
}
