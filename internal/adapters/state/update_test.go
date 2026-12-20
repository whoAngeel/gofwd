package state_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/whoAngeel/gofwd/internal/adapters/state"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestUpdate_ConcurrentWritersLoseNothing(t *testing.T) {
	t.Parallel()
	s := state.NewJSONStore(filepath.Join(t.TempDir(), "state.json"))
	const n = 20

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := forwarding.Key{Host: "h", Remote: forwarding.Port(1000 + i)}
			errs <- s.Update(context.Background(), func(b *forwarding.Book) error {
				return b.Assign(k, forwarding.Port(2000+i))
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
	}

	got, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Mappings()) != n {
		t.Errorf("mappings = %d, want %d (lost writes)", len(got.Mappings()), n)
	}
}

func TestUpdate_FnErrorDoesNotSave(t *testing.T) {
	t.Parallel()
	s := state.NewJSONStore(filepath.Join(t.TempDir(), "state.json"))
	errBoom := errors.New("boom")

	err := s.Update(context.Background(), func(b *forwarding.Book) error {
		if err := b.Assign(forwarding.Key{Host: "h", Remote: 80}, 80); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	got, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Mappings()) != 0 {
		t.Errorf("mappings = %+v, want none", got.Mappings())
	}
}
