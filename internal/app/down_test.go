package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// downBook has two hosts: "a" with 8080 (alias api) and 9090 active plus an
// inactive 7070, and "b" with 80 (alias api) active.
func downBook(t *testing.T) *forwarding.Book {
	t.Helper()
	return newBook(t,
		seed{Host: "a", Remote: 8080, Local: 8080, Alias: "api", Active: true},
		seed{Host: "a", Remote: 9090, Local: 9090, Alias: "db", Active: true},
		seed{Host: "a", Remote: 7070, Local: 7070},
		seed{Host: "b", Remote: 80, Local: 8081, Alias: "api", Active: true},
	)
}

func aliveTunneler(hosts ...forwarding.Host) *fakeTunneler {
	tun := newFakeTunneler()
	for _, h := range hosts {
		tun.alive[h] = true
	}
	return tun
}

func TestDown_All(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(closed) != 3 {
		t.Errorf("closed = %d mappings, want 3", len(closed))
	}
	if len(tun.cancelled) != 3 {
		t.Errorf("Cancel calls = %d, want 3", len(tun.cancelled))
	}
	if !slices.Equal(tun.shutdowns, []forwarding.Host{"a", "b"}) {
		t.Errorf("shutdowns = %v, want [a b]", tun.shutdowns)
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
	if got := store.book.Active(); len(got) != 0 {
		t.Errorf("still active: %+v", got)
	}
	if _, ok := store.book.Mapping(forwarding.Key{Host: "a", Remote: 8080}); !ok {
		t.Error("mapping forgotten; Down should only deactivate")
	}
}

func TestDown_AllNothingActive(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(closed) != 0 || store.saves != 0 || len(tun.shutdowns) != 0 {
		t.Errorf("closed=%v saves=%d shutdowns=%v, want nothing", closed, store.saves, tun.shutdowns)
	}
}

func TestDown_Targets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		target       string
		wantKey      forwarding.Key
		wantShutdown []forwarding.Host
	}{
		{
			name:    "host:port",
			target:  "a:8080",
			wantKey: forwarding.Key{Host: "a", Remote: 8080},
		},
		{
			name:         "host:alias shuts down emptied host",
			target:       "b:api",
			wantKey:      forwarding.Key{Host: "b", Remote: 80},
			wantShutdown: []forwarding.Host{"b"},
		},
		{
			name:    "unique alias",
			target:  "db",
			wantKey: forwarding.Key{Host: "a", Remote: 9090},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(downBook(t))
			tun := aliveTunneler("a", "b")
			d := app.NewDown(store, tun)

			closed, err := d.Execute(context.Background(), []string{tc.target}, false)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(closed) != 1 || closed[0].Key() != tc.wantKey {
				t.Fatalf("closed = %+v, want %s", closed, tc.wantKey)
			}
			if len(tun.cancelled) != 1 || tun.cancelled[0].Key() != tc.wantKey {
				t.Errorf("cancelled = %+v, want %s", tun.cancelled, tc.wantKey)
			}
			if !slices.Equal(tun.shutdowns, tc.wantShutdown) {
				t.Errorf("shutdowns = %v, want %v", tun.shutdowns, tc.wantShutdown)
			}
			if store.book.IsActive(tc.wantKey) {
				t.Errorf("%s still active", tc.wantKey)
			}
			if store.saves != 1 {
				t.Errorf("Save calls = %d, want 1", store.saves)
			}
		})
	}
}

func TestDown_AmbiguousAlias(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"api"}, false)
	if !errors.Is(err, forwarding.ErrAmbiguousAlias) {
		t.Fatalf("err = %v, want ErrAmbiguousAlias", err)
	}
	if len(closed) != 0 || len(tun.cancelled) != 0 || store.saves != 0 {
		t.Errorf("closed=%v cancelled=%v saves=%d, want nothing", closed, tun.cancelled, store.saves)
	}
}

func TestDown_NotActiveTarget(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"a:7070"}, false)
	if !errors.Is(err, forwarding.ErrUnknownTarget) {
		t.Fatalf("err = %v, want ErrUnknownTarget", err)
	}
	if len(closed) != 0 || len(tun.cancelled) != 0 || store.saves != 0 {
		t.Errorf("closed=%v cancelled=%v saves=%d, want nothing", closed, tun.cancelled, store.saves)
	}
}

func TestDown_UnknownTarget(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"a:1234", "ghost", "a:ghost"} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			d := app.NewDown(newFakeStore(downBook(t)), aliveTunneler("a", "b"))
			_, err := d.Execute(context.Background(), []string{target}, false)
			if !errors.Is(err, forwarding.ErrUnknownTarget) {
				t.Fatalf("err = %v, want ErrUnknownTarget", err)
			}
		})
	}
}

func TestDown_DuplicateTargetsCancelOnce(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"db", "a:db", "a:9090"}, false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(closed) != 1 || len(tun.cancelled) != 1 {
		t.Errorf("closed=%d cancelled=%d, want 1 each", len(closed), len(tun.cancelled))
	}
}

func TestDown_DeadMasterMarksInactiveWithoutCancel(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := newFakeTunneler() // no host alive
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"a:8080"}, false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(closed) != 1 {
		t.Errorf("closed = %d, want 1", len(closed))
	}
	if len(tun.cancelled) != 0 {
		t.Errorf("Cancel called %d times, want 0", len(tun.cancelled))
	}
	if len(tun.shutdowns) != 0 {
		t.Errorf("Shutdown called for %v, want none (master is dead)", tun.shutdowns)
	}
	if store.book.IsActive(forwarding.Key{Host: "a", Remote: 8080}) {
		t.Error("mapping still active")
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
}

func TestDown_CancelErrorKeepsActive(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	key := forwarding.Key{Host: "a", Remote: 8080}
	tun.cancelErr[key] = errBoom
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"a:8080"}, false)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(closed) != 0 {
		t.Errorf("closed = %+v, want none", closed)
	}
	if !store.book.IsActive(key) {
		t.Error("mapping marked inactive despite Cancel error")
	}
	if store.saves != 0 {
		t.Errorf("Save calls = %d, want 0", store.saves)
	}
	if len(tun.shutdowns) != 0 {
		t.Errorf("shutdowns = %v, want none", tun.shutdowns)
	}
}

func TestDown_CancelErrorDoesNotStopOthersNorShutdownHost(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	failing := forwarding.Key{Host: "a", Remote: 8080}
	tun.cancelErr[failing] = errBoom
	d := app.NewDown(store, tun)

	closed, err := d.Execute(context.Background(), []string{"a:8080", "a:9090"}, false)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(closed) != 1 || closed[0].Remote != 9090 {
		t.Fatalf("closed = %+v, want only 9090", closed)
	}
	if !store.book.IsActive(failing) {
		t.Error("failed mapping should stay active")
	}
	if len(tun.shutdowns) != 0 {
		t.Errorf("shutdowns = %v, want none (host still has an active forward)", tun.shutdowns)
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
}

func TestDown_ShutdownOnlyWhenHostHasNoActiveLeft(t *testing.T) {
	t.Parallel()
	store := newFakeStore(downBook(t))
	tun := aliveTunneler("a", "b")
	d := app.NewDown(store, tun)

	if _, err := d.Execute(context.Background(), []string{"a:8080"}, false); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if len(tun.shutdowns) != 0 {
		t.Fatalf("shutdowns after first = %v, want none", tun.shutdowns)
	}
	if _, err := d.Execute(context.Background(), []string{"a:9090"}, false); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if !slices.Equal(tun.shutdowns, []forwarding.Host{"a"}) {
		t.Errorf("shutdowns = %v, want [a]", tun.shutdowns)
	}
}

func TestDown_StoreAndTunnelerErrors(t *testing.T) {
	t.Parallel()
	t.Run("load", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(nil)
		store.loadErr = errBoom
		_, err := app.NewDown(store, newFakeTunneler()).Execute(context.Background(), nil, true)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
	t.Run("alive", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(downBook(t))
		tun := aliveTunneler("b")
		tun.aliveErr["a"] = errBoom
		closed, err := app.NewDown(store, tun).Execute(context.Background(), nil, true)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
		if len(closed) != 1 || closed[0].Host != "b" {
			t.Errorf("closed = %+v, want only host b", closed)
		}
		if !store.book.IsActive(forwarding.Key{Host: "a", Remote: 8080}) {
			t.Error("host a mapping should stay active when Alive fails")
		}
	})
	t.Run("shutdown", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(downBook(t))
		tun := aliveTunneler("a", "b")
		tun.shutErr["b"] = errBoom
		_, err := app.NewDown(store, tun).Execute(context.Background(), []string{"b:api"}, false)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
		if store.saves != 1 {
			t.Errorf("Save calls = %d, want 1 (close still persisted)", store.saves)
		}
	})
	t.Run("save", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(downBook(t))
		store.saveErr = errBoom
		_, err := app.NewDown(store, aliveTunneler("a", "b")).Execute(context.Background(), nil, true)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
}
