package state_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/whoAngeel/gofwd/internal/adapters/state"
)

func TestLockIsExclusive(t *testing.T) {
	t.Parallel()
	store := state.NewJSONStore(filepath.Join(t.TempDir(), "nested", "state.json"))

	unlock, err := store.Lock(context.Background())
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := store.Lock(ctx); !errors.Is(err, state.ErrLocked) {
		t.Fatalf("second Lock while held: got %v, want ErrLocked", err)
	}

	if err := unlock(); err != nil {
		t.Fatalf("unlock: %v", err)
	}

	unlock2, err := store.Lock(context.Background())
	if err != nil {
		t.Fatalf("Lock after release: %v", err)
	}
	if err := unlock2(); err != nil {
		t.Fatalf("second unlock: %v", err)
	}
}
