// Package forwarding is the pure domain of gofwd: hosts, ports, aliases,
// mappings and the Book aggregate. It performs no IO.
package forwarding

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Host is an SSH destination (a name from ssh_config or user@host).
type Host string

// Validate rejects empty hosts, hosts with whitespace and hosts starting
// with "-" (which ssh would parse as an option).
func (h Host) Validate() error {
	s := string(h)
	switch {
	case s == "":
		return fmt.Errorf("host must not be empty: %w", ErrInvalidHost)
	case strings.ContainsFunc(s, unicode.IsSpace):
		return fmt.Errorf("host %q must not contain whitespace: %w", s, ErrInvalidHost)
	case strings.HasPrefix(s, "-"):
		return fmt.Errorf("host %q must not start with '-': %w", s, ErrInvalidHost)
	}
	return nil
}

// Port is a TCP port number.
type Port int

// Validate checks that the port is within 1..65535.
func (p Port) Validate() error {
	if p < 1 || p > 65535 {
		return fmt.Errorf("port %d out of range 1..65535: %w", int(p), ErrInvalidPort)
	}
	return nil
}

// String returns the decimal representation of the port.
func (p Port) String() string { return strconv.Itoa(int(p)) }

// Alias is a short, user-chosen name for a remote port.
type Alias string

// Validate checks the alias against ^[a-z0-9][a-z0-9_-]{0,31}$.
func (a Alias) Validate() error {
	s := string(a)
	if len(s) == 0 || len(s) > 32 {
		return fmt.Errorf("alias %q must be 1..32 characters: %w", s, ErrInvalidAlias)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if isAlnum || (i > 0 && (c == '_' || c == '-')) {
			continue
		}
		return fmt.Errorf("alias %q has invalid character at position %d: %w", s, i, ErrInvalidAlias)
	}
	return nil
}

// Profile is the name of a saved set of remote ports on a host.
type Profile string

// Validate checks the profile against ^[a-z0-9][a-z0-9_-]{0,31}$.
func (p Profile) Validate() error {
	s := string(p)
	if len(s) == 0 || len(s) > 32 {
		return fmt.Errorf("profile %q must be 1..32 characters: %w", s, ErrInvalidProfile)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if isAlnum || (i > 0 && (c == '_' || c == '-')) {
			continue
		}
		return fmt.Errorf("profile %q has invalid character at position %d: %w", s, i, ErrInvalidProfile)
	}
	return nil
}

// ParseProfileRef parses "@name". ok is false, with no error, when s does not
// start with "@" (it is not a profile reference).
func ParseProfileRef(s string) (p Profile, ok bool, err error) {
	name, found := strings.CutPrefix(s, "@")
	if !found {
		return "", false, nil
	}
	p = Profile(name)
	if err := p.Validate(); err != nil {
		return "", true, fmt.Errorf("reference %q: %w", s, err)
	}
	return p, true, nil
}

// ParseHostProfileRef parses "host:@name", splitting on the last colon. ok is
// false, with no error, when s has no colon followed by "@".
func ParseHostProfileRef(s string) (h Host, p Profile, ok bool, err error) {
	i := strings.LastIndex(s, ":")
	if i < 0 || !strings.HasPrefix(s[i+1:], "@") {
		return "", "", false, nil
	}
	h = Host(s[:i])
	if err := h.Validate(); err != nil {
		return "", "", true, fmt.Errorf("reference %q: %w", s, err)
	}
	p = Profile(s[i+2:])
	if err := p.Validate(); err != nil {
		return "", "", true, fmt.Errorf("reference %q: %w", s, err)
	}
	return h, p, true, nil
}

// Key identifies a forward: a remote port on a host.
type Key struct {
	Host   Host
	Remote Port
}

// String returns "host:remote".
func (k Key) String() string { return string(k.Host) + ":" + k.Remote.String() }

// ParseKey parses "host:remote", splitting on the last colon.
func ParseKey(s string) (Key, error) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return Key{}, fmt.Errorf("key %q: expected host:port: %w", s, ErrUnknownTarget)
	}
	h := Host(s[:i])
	if err := h.Validate(); err != nil {
		return Key{}, fmt.Errorf("key %q: %w", s, err)
	}
	n, err := strconv.Atoi(s[i+1:])
	if err != nil {
		return Key{}, fmt.Errorf("key %q: %w", s, ErrInvalidPort)
	}
	p := Port(n)
	if err := p.Validate(); err != nil {
		return Key{}, fmt.Errorf("key %q: %w", s, err)
	}
	return Key{Host: h, Remote: p}, nil
}

func compareKeys(a, b Key) int {
	return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Remote, b.Remote))
}

// PortMapping binds a remote port on a host to a local port.
type PortMapping struct {
	Host   Host
	Remote Port
	Local  Port
	Alias  Alias
}

// Key returns the mapping's identity.
func (m PortMapping) Key() Key { return Key{Host: m.Host, Remote: m.Remote} }

// Status is the observed state of a tunnel.
type Status int

// Tunnel statuses.
const (
	StatusUp Status = iota
	StatusStale
	StatusDown
)

// String returns "up", "stale" or "down".
func (s Status) String() string {
	switch s {
	case StatusUp:
		return "up"
	case StatusStale:
		return "stale"
	case StatusDown:
		return "down"
	}
	return "unknown"
}

// Tunnel is a mapping together with its observed status.
type Tunnel struct {
	PortMapping
	Status Status
}

// Listener is a TCP listener found on a remote host. Process may be empty.
type Listener struct {
	Port    Port
	Process string
}

// Target is a user-supplied reference to a forward: a port, an alias or both.
type Target struct {
	Port  Port
	Alias Alias
}

// ParseTarget parses "8080", "api" or "8080=api".
func ParseTarget(s string) (Target, error) {
	if s == "" {
		return Target{}, fmt.Errorf("empty target: %w", ErrUnknownTarget)
	}
	if left, right, ok := strings.Cut(s, "="); ok {
		n, err := strconv.Atoi(left)
		if err != nil {
			return Target{}, fmt.Errorf("target %q: %w", s, ErrInvalidPort)
		}
		p := Port(n)
		if err := p.Validate(); err != nil {
			return Target{}, fmt.Errorf("target %q: %w", s, err)
		}
		a := Alias(right)
		if err := a.Validate(); err != nil {
			return Target{}, fmt.Errorf("target %q: %w", s, err)
		}
		return Target{Port: p, Alias: a}, nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		p := Port(n)
		if err := p.Validate(); err != nil {
			return Target{}, fmt.Errorf("target %q: %w", s, err)
		}
		return Target{Port: p}, nil
	}
	a := Alias(s)
	if err := a.Validate(); err != nil {
		return Target{}, fmt.Errorf("target %q: %w", s, err)
	}
	return Target{Alias: a}, nil
}

// Candidates returns the preferred local ports for a remote port: the same
// number, then 10000+remote when it fits in 65535. The app layer probes them
// in order and falls back to an OS-assigned port.
func Candidates(remote Port) []Port {
	out := []Port{remote}
	if remote+10000 <= 65535 {
		out = append(out, remote+10000)
	}
	return out
}
