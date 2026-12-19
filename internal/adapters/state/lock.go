package state

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lockPollInterval is how often Lock retries while another process holds it.
const lockPollInterval = 100 * time.Millisecond

// ErrLocked is returned when the state lock could not be acquired in time.
var ErrLocked = errors.New("another gofwd process is using the state file")

// Lock takes an exclusive advisory lock (flock) on <state path>.lock, so
// concurrent gofwd invocations cannot interleave their load-modify-save
// cycles. It retries until ctx is done. Call unlock to release it.
//
// It is meant for short-lived CLI commands. A long-running caller (a future
// TUI) should lock per update instead of holding it for its whole lifetime.
func (s *JSONStore) Lock(ctx context.Context) (unlock func() error, err error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, fmt.Errorf("creating state dir: %w", err)
	}
	lockPath := s.path + ".lock"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening lock file %s: %w", lockPath, err)
	}

	ticker := time.NewTicker(lockPollInterval)
	defer ticker.Stop()
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() error {
				uerr := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				cerr := f.Close()
				if uerr != nil {
					return fmt.Errorf("releasing state lock: %w", uerr)
				}
				if cerr != nil {
					return fmt.Errorf("closing lock file: %w", cerr)
				}
				return nil
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, fmt.Errorf("locking %s: %w", lockPath, err)
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, fmt.Errorf("%w: %w", ErrLocked, ctx.Err())
		case <-ticker.C:
		}
	}
}
