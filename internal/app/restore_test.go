package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestRestore_HealthyIsUntouched(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Active: true}))
	tn := newFakeTunneler()
	tn.alive["h"] = true

	got, err := app.NewRestore(store, tn, newFakeProber(8080)).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || got[0].Before != forwarding.StatusUp || got[0].Restored {
		t.Fatalf("results = %+v, want one healthy, not restored", got)
	}
	if len(tn.forwarded) != 0 {
		t.Errorf("Forward called for healthy tunnel: %+v", tn.forwarded)
	}
}

func TestRestore_MasterDeadReforwardsSameLocal(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 18080, Active: true}))
	tn := newFakeTunneler()

	got, err := app.NewRestore(store, tn, newFakeProber()).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || !got[0].Restored || got[0].Reassigned || got[0].Before != forwarding.StatusStale {
		t.Fatalf("results = %+v, want restored on same local", got)
	}
	if len(tn.forwarded) != 1 || tn.forwarded[0].Local != 18080 {
		t.Errorf("forwarded = %+v, want local 18080", tn.forwarded)
	}
}

func TestRestore_MasterAliveForwardMissing(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Active: true}))
	tn := newFakeTunneler()
	tn.alive["h"] = true

	got, err := app.NewRestore(store, tn, newFakeProber()).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || !got[0].Restored || got[0].Before != forwarding.StatusStale {
		t.Fatalf("results = %+v, want restored", got)
	}
	if len(tn.forwarded) != 1 {
		t.Errorf("forwarded = %+v, want one Forward", tn.forwarded)
	}
}

func TestRestore_LocalTakenIsReassigned(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Active: true}))
	tn := newFakeTunneler()

	got, err := app.NewRestore(store, tn, newFakeProber(8080)).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || !got[0].Restored || !got[0].Reassigned || got[0].PreviousLocal != 8080 {
		t.Fatalf("results = %+v, want reassigned from 8080", got)
	}
	if got[0].Mapping.Local != 18080 {
		t.Errorf("new local = %d, want 18080", got[0].Mapping.Local)
	}
	m, _ := store.book.Mapping(forwarding.Key{Host: "h", Remote: 8080})
	if m.Local != 18080 {
		t.Errorf("saved local = %d, want 18080", m.Local)
	}
}

func TestRestore_ForwardErrorIsCollectedAndOthersContinue(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "h", Remote: 3000, Local: 3000, Active: true},
		seed{Host: "h", Remote: 8080, Local: 8080, Active: true},
	))
	tn := newFakeTunneler()
	tn.forwardErr[forwarding.Key{Host: "h", Remote: 3000}] = errBoom

	got, err := app.NewRestore(store, tn, newFakeProber()).Execute(context.Background(), nil)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(got) != 1 || got[0].Mapping.Remote != 8080 || !got[0].Restored {
		t.Fatalf("results = %+v, want only 8080 restored", got)
	}
	if !store.book.IsActive(forwarding.Key{Host: "h", Remote: 3000}) {
		t.Error("failed mapping must stay active")
	}
}

func TestRestore_HostFilter(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "a", Remote: 80, Local: 80, Active: true},
		seed{Host: "b", Remote: 81, Local: 81, Active: true},
	))
	tn := newFakeTunneler()

	got, err := app.NewRestore(store, tn, newFakeProber()).Execute(context.Background(), []forwarding.Host{"b"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || got[0].Mapping.Host != "b" {
		t.Fatalf("results = %+v, want only host b", got)
	}
	if len(tn.forwarded) != 1 || tn.forwarded[0].Host != "b" {
		t.Errorf("forwarded = %+v, want only host b", tn.forwarded)
	}
}

func TestRestore_AliveIsCachedPerHost(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "h", Remote: 80, Local: 80, Active: true},
		seed{Host: "h", Remote: 81, Local: 81, Active: true},
	))
	tn := newFakeTunneler()

	if _, err := app.NewRestore(store, tn, newFakeProber()).Execute(context.Background(), nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if n := tn.aliveCalls["h"]; n != 1 {
		t.Errorf("Alive calls = %d, want 1", n)
	}
}

func TestRestore_InvalidHost(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	_, err := app.NewRestore(store, newFakeTunneler(), newFakeProber()).
		Execute(context.Background(), []forwarding.Host{"-bad"})
	if !errors.Is(err, forwarding.ErrInvalidHost) {
		t.Fatalf("err = %v, want ErrInvalidHost", err)
	}
}
