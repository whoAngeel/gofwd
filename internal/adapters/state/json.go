// Package state persists the Book as a JSON file.
package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

const (
	// stateVersion is the version written by Save. Load also accepts
	// legacyStateVersion, which has no profiles.
	stateVersion       = 2
	legacyStateVersion = 1
	// lockTimeout bounds how long Update waits for another gofwd to finish.
	lockTimeout = 10 * time.Second
)

type dtoEntry struct {
	Local int    `json:"local"`
	Alias string `json:"alias,omitempty"`
}

type dto struct {
	Version  int                         `json:"version"`
	Mappings map[string]dtoEntry         `json:"mappings"`
	Active   []string                    `json:"active"`
	Profiles map[string]map[string][]int `json:"profiles,omitempty"`
}

// JSONStore is a file-backed StateStore.
type JSONStore struct {
	path string
}

var _ ports.StateStore = (*JSONStore)(nil)

// NewJSONStore returns a store that reads and writes path.
func NewJSONStore(path string) *JSONStore { return &JSONStore{path: path} }

// DefaultPath returns $XDG_STATE_HOME/gofwd/state.json, falling back to
// ~/.local/state/gofwd/state.json.
func DefaultPath() (string, error) {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "gofwd", "state.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "gofwd", "state.json"), nil
}

// Load reads the book; a missing file yields an empty book.
func (s *JSONStore) Load(ctx context.Context) (*forwarding.Book, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return forwarding.NewBook(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading state %s: %w", s.path, err)
	}
	var d dto
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("parsing state %s: %w", s.path, err)
	}
	if d.Version != stateVersion && d.Version != legacyStateVersion {
		return nil, fmt.Errorf("state %s: unsupported version %d", s.path, d.Version)
	}
	snap := forwarding.Snapshot{Entries: make(map[forwarding.Key]forwarding.Entry, len(d.Mappings))}
	for ks, e := range d.Mappings {
		k, err := forwarding.ParseKey(ks)
		if err != nil {
			return nil, fmt.Errorf("state %s: %w", s.path, err)
		}
		snap.Entries[k] = forwarding.Entry{Local: forwarding.Port(e.Local), Alias: forwarding.Alias(e.Alias)}
	}
	for _, ks := range d.Active {
		k, err := forwarding.ParseKey(ks)
		if err != nil {
			return nil, fmt.Errorf("state %s: %w", s.path, err)
		}
		snap.Active = append(snap.Active, k)
	}
	if len(d.Profiles) > 0 {
		snap.Profiles = make(map[forwarding.Host]map[forwarding.Profile][]forwarding.Port, len(d.Profiles))
		for hs, byName := range d.Profiles {
			m := make(map[forwarding.Profile][]forwarding.Port, len(byName))
			for name, ps := range byName {
				ports := make([]forwarding.Port, 0, len(ps))
				for _, p := range ps {
					ports = append(ports, forwarding.Port(p))
				}
				m[forwarding.Profile(name)] = ports
			}
			snap.Profiles[forwarding.Host(hs)] = m
		}
	}
	b, err := forwarding.RestoreBook(snap)
	if err != nil {
		return nil, fmt.Errorf("state %s: %w", s.path, err)
	}
	return b, nil
}

// Update locks the state, loads the book, applies fn and saves the result
// (only if fn returns nil), then unlocks. Waiting for the lock is bounded by
// lockTimeout.
func (s *JSONStore) Update(ctx context.Context, fn func(*forwarding.Book) error) (err error) {
	lockCtx, cancel := context.WithTimeout(ctx, lockTimeout)
	unlock, lerr := s.Lock(lockCtx)
	cancel()
	if lerr != nil {
		return lerr
	}
	defer func() {
		if uerr := unlock(); uerr != nil {
			err = errors.Join(err, uerr)
		}
	}()

	b, err := s.Load(ctx)
	if err != nil {
		return err
	}
	before := b.Snapshot()
	if err := fn(b); err != nil {
		return err
	}
	if b.Snapshot().Equal(before) {
		return nil // nothing changed: don't rewrite the file
	}
	return s.Save(ctx, b)
}

// Save writes the book atomically (temp file + rename).
func (s *JSONStore) Save(ctx context.Context, b *forwarding.Book) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	snap := b.Snapshot()
	d := dto{
		Version:  stateVersion,
		Mappings: make(map[string]dtoEntry, len(snap.Entries)),
		Active:   make([]string, 0, len(snap.Active)),
	}
	for k, e := range snap.Entries {
		d.Mappings[k.String()] = dtoEntry{Local: int(e.Local), Alias: string(e.Alias)}
	}
	for _, k := range snap.Active {
		d.Active = append(d.Active, k.String())
	}
	if len(snap.Profiles) > 0 {
		d.Profiles = make(map[string]map[string][]int, len(snap.Profiles))
		for h, byName := range snap.Profiles {
			m := make(map[string][]int, len(byName))
			for name, ps := range byName {
				ints := make([]int, 0, len(ps))
				for _, p := range ps {
					ints = append(ints, int(p))
				}
				m[string(name)] = ints
			}
			d.Profiles[string(h)] = m
		}
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating state dir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp state file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err = enc.Encode(d); err != nil {
		return fmt.Errorf("encoding state: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("syncing state: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("closing temp state file: %w", err)
	}
	if err = os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("setting state permissions: %w", err)
	}
	if err = os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replacing state file: %w", err)
	}
	return nil
}
