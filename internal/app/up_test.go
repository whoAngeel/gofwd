package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const testHost forwarding.Host = "srv"

func TestUp_NoTargets(t *testing.T) {
	t.Parallel()
	u := app.NewUp(newFakeStore(nil), newFakeTunneler(), newFakeProber())
	_, err := u.Execute(context.Background(), testHost, nil)
	if !errors.Is(err, forwarding.ErrNoTargets) {
		t.Fatalf("err = %v, want ErrNoTargets", err)
	}
}

func TestUp_InvalidHost(t *testing.T) {
	t.Parallel()
	for _, h := range []forwarding.Host{"", "-oProxy", "a b"} {
		t.Run(string(h), func(t *testing.T) {
			t.Parallel()
			tun := newFakeTunneler()
			u := app.NewUp(newFakeStore(nil), tun, newFakeProber())
			_, err := u.Execute(context.Background(), h, []string{"8080"})
			if !errors.Is(err, forwarding.ErrInvalidHost) {
				t.Fatalf("err = %v, want ErrInvalidHost", err)
			}
			if len(tun.forwarded) != 0 {
				t.Fatalf("Forward called %d times, want 0", len(tun.forwarded))
			}
		})
	}
}

func TestUp_NewMappingPortSelection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		target       string
		busy         []forwarding.Port
		book         []seed
		wantLocal    forwarding.Port
		wantFallback bool
		wantAnyFree  bool
	}{
		{
			name:      "same port free",
			target:    "8080",
			wantLocal: 8080,
		},
		{
			name:         "same port busy uses remote+10000",
			target:       "8080",
			busy:         []forwarding.Port{8080},
			wantLocal:    18080,
			wantFallback: true,
		},
		{
			name:         "both busy uses AnyFree",
			target:       "8080",
			busy:         []forwarding.Port{8080, 18080},
			wantLocal:    54321,
			wantFallback: true,
			wantAnyFree:  true,
		},
		{
			name:         "remote+10000 out of range uses AnyFree",
			target:       "60000",
			busy:         []forwarding.Port{60000},
			wantLocal:    54321,
			wantFallback: true,
			wantAnyFree:  true,
		},
		{
			name:         "same port held by another mapping is skipped",
			target:       "8080",
			book:         []seed{{Host: "other", Remote: 1, Local: 8080}},
			wantLocal:    18080,
			wantFallback: true,
		},
		{
			name:         "candidate held by another mapping is skipped",
			target:       "8080",
			busy:         []forwarding.Port{8080},
			book:         []seed{{Host: "other", Remote: 1, Local: 18080}},
			wantLocal:    54321,
			wantFallback: true,
			wantAnyFree:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(newBook(t, tc.book...))
			tun := newFakeTunneler()
			prober := newFakeProber(tc.busy...)
			u := app.NewUp(store, tun, prober)

			res, err := u.Execute(context.Background(), testHost, []string{tc.target})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(res) != 1 {
				t.Fatalf("got %d results, want 1", len(res))
			}
			r := res[0]
			if r.Mapping.Local != tc.wantLocal {
				t.Errorf("Local = %d, want %d", r.Mapping.Local, tc.wantLocal)
			}
			if r.Fallback != tc.wantFallback {
				t.Errorf("Fallback = %v, want %v", r.Fallback, tc.wantFallback)
			}
			if r.Reassigned || r.AlreadyActive {
				t.Errorf("Reassigned=%v AlreadyActive=%v, want both false", r.Reassigned, r.AlreadyActive)
			}
			if (prober.anyFreeCalls > 0) != tc.wantAnyFree {
				t.Errorf("AnyFree calls = %d, want used=%v", prober.anyFreeCalls, tc.wantAnyFree)
			}
			if len(tun.forwarded) != 1 || tun.forwarded[0].Local != tc.wantLocal {
				t.Errorf("forwarded = %+v, want one with Local %d", tun.forwarded, tc.wantLocal)
			}
			if store.saves != 1 {
				t.Errorf("Save calls = %d, want 1", store.saves)
			}
			k := forwarding.Key{Host: testHost, Remote: r.Mapping.Remote}
			if !store.book.IsActive(k) {
				t.Errorf("%s not marked active", k)
			}
		})
	}
}

func TestUp_ExistingMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		busy         []forwarding.Port
		wantLocal    forwarding.Port
		wantReassign bool
	}{
		{name: "reused when free (stable port)", wantLocal: 18080},
		{name: "reassigned when local busy", busy: []forwarding.Port{18080}, wantLocal: 8080, wantReassign: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 18080, Alias: "api"}))
			tun := newFakeTunneler()
			u := app.NewUp(store, tun, newFakeProber(tc.busy...))

			res, err := u.Execute(context.Background(), testHost, []string{"8080"})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			r := res[0]
			if r.Mapping.Local != tc.wantLocal {
				t.Errorf("Local = %d, want %d", r.Mapping.Local, tc.wantLocal)
			}
			if r.Reassigned != tc.wantReassign {
				t.Errorf("Reassigned = %v, want %v", r.Reassigned, tc.wantReassign)
			}
			if tc.wantReassign && r.PreviousLocal != 18080 {
				t.Errorf("PreviousLocal = %d, want 18080", r.PreviousLocal)
			}
			if !tc.wantReassign && r.PreviousLocal != 0 {
				t.Errorf("PreviousLocal = %d, want 0", r.PreviousLocal)
			}
			if r.Fallback {
				t.Error("Fallback = true for an existing mapping")
			}
			if r.Mapping.Alias != "api" {
				t.Errorf("Alias = %q, want api (kept)", r.Mapping.Alias)
			}
			if len(tun.forwarded) != 1 || tun.forwarded[0].Local != tc.wantLocal {
				t.Errorf("forwarded = %+v", tun.forwarded)
			}
		})
	}
}

func TestUp_AliasAssignment(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"8080=api"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res[0].Mapping.Alias != "api" {
		t.Errorf("result alias = %q, want api", res[0].Mapping.Alias)
	}
	if len(tun.forwarded) != 1 || tun.forwarded[0].Alias != "api" {
		t.Errorf("forwarded = %+v, want alias api", tun.forwarded)
	}
	m, ok := store.book.Mapping(forwarding.Key{Host: testHost, Remote: 8080})
	if !ok || m.Alias != "api" {
		t.Errorf("stored mapping = %+v ok=%v, want alias api", m, ok)
	}
}

func TestUp_AliasTargetResolvesExisting(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 8080, Alias: "api"}))
	tun := newFakeTunneler()
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"api"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res[0].Mapping.Remote != 8080 || res[0].Mapping.Local != 8080 {
		t.Errorf("mapping = %+v, want 8080->8080", res[0].Mapping)
	}
	if len(tun.forwarded) != 1 || tun.forwarded[0].Remote != 8080 {
		t.Errorf("forwarded = %+v", tun.forwarded)
	}
}

func TestUp_UnknownAliasTarget(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"nope"})
	if !errors.Is(err, forwarding.ErrUnknownTarget) {
		t.Fatalf("err = %v, want ErrUnknownTarget", err)
	}
	if len(res) != 0 || len(tun.forwarded) != 0 {
		t.Errorf("results=%v forwarded=%v, want none", res, tun.forwarded)
	}
	if store.saves != 0 {
		t.Errorf("Save calls = %d, want 0", store.saves)
	}
}

func TestUp_InvalidTarget(t *testing.T) {
	t.Parallel()
	u := app.NewUp(newFakeStore(nil), newFakeTunneler(), newFakeProber())
	_, err := u.Execute(context.Background(), testHost, []string{"99999"})
	if !errors.Is(err, forwarding.ErrInvalidPort) {
		t.Fatalf("err = %v, want ErrInvalidPort", err)
	}
}

func TestUp_AlreadyActiveAndAlive(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 8080, Active: true}))
	tun := newFakeTunneler()
	tun.alive[testHost] = true
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"8080"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(res) != 1 || !res[0].AlreadyActive {
		t.Fatalf("results = %+v, want AlreadyActive", res)
	}
	if len(tun.forwarded) != 0 {
		t.Errorf("Forward called %d times, want 0", len(tun.forwarded))
	}
	if store.saves != 0 {
		t.Errorf("Save calls = %d, want 0 (nothing changed)", store.saves)
	}
}

func TestUp_AlreadyActiveSetsAlias(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 8080, Active: true}))
	tun := newFakeTunneler()
	tun.alive[testHost] = true
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"8080=web"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !res[0].AlreadyActive || res[0].Mapping.Alias != "web" {
		t.Errorf("result = %+v, want AlreadyActive with alias web", res[0])
	}
	if len(tun.forwarded) != 0 {
		t.Errorf("Forward called %d times, want 0", len(tun.forwarded))
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
}

func TestUp_ActiveButMasterDeadReforwards(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 18080, Active: true}))
	tun := newFakeTunneler()
	tun.alive[testHost] = false
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"8080"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res[0].AlreadyActive {
		t.Error("AlreadyActive = true with dead master")
	}
	if len(tun.forwarded) != 1 {
		t.Fatalf("Forward called %d times, want 1", len(tun.forwarded))
	}
	if tun.forwarded[0].Local != 18080 {
		t.Errorf("Local = %d, want stable 18080", tun.forwarded[0].Local)
	}
	if !store.book.IsActive(forwarding.Key{Host: testHost, Remote: 8080}) {
		t.Error("mapping not active after re-forward")
	}
}

func TestUp_AliveError(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: testHost, Remote: 8080, Local: 8080, Active: true}))
	tun := newFakeTunneler()
	tun.aliveErr[testHost] = errBoom
	u := app.NewUp(store, tun, newFakeProber())

	_, err := u.Execute(context.Background(), testHost, []string{"8080"})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(tun.forwarded) != 0 {
		t.Errorf("Forward called %d times, want 0", len(tun.forwarded))
	}
}

func TestUp_ForwardErrorDoesNotStopOthers(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	tun.forwardErr[forwarding.Key{Host: testHost, Remote: 8080}] = errBoom
	u := app.NewUp(store, tun, newFakeProber())

	res, err := u.Execute(context.Background(), testHost, []string{"8080", "9090", "7070"})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want it to wrap errBoom", err)
	}
	if len(res) != 2 || res[0].Mapping.Remote != 9090 || res[1].Mapping.Remote != 7070 {
		t.Fatalf("results = %+v, want 9090 and 7070", res)
	}
	if len(tun.forwarded) != 3 {
		t.Errorf("Forward called %d times, want 3", len(tun.forwarded))
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
	if store.book.IsActive(forwarding.Key{Host: testHost, Remote: 8080}) {
		t.Error("failed target marked active")
	}
	for _, p := range []forwarding.Port{9090, 7070} {
		if !store.book.IsActive(forwarding.Key{Host: testHost, Remote: p}) {
			t.Errorf("port %d not saved as active", p)
		}
	}
}

func TestUp_JoinsMultipleErrors(t *testing.T) {
	t.Parallel()
	tun := newFakeTunneler()
	tun.forwardErr[forwarding.Key{Host: testHost, Remote: 8080}] = errBoom
	u := app.NewUp(newFakeStore(nil), tun, newFakeProber())

	_, err := u.Execute(context.Background(), testHost, []string{"8080", "nope", "!!"})
	for _, want := range []error{errBoom, forwarding.ErrUnknownTarget, forwarding.ErrInvalidAlias} {
		if !errors.Is(err, want) {
			t.Errorf("err = %v, want it to wrap %v", err, want)
		}
	}
}

func TestUp_SaveCalledOnceForManyTargets(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	u := app.NewUp(store, newFakeTunneler(), newFakeProber())

	if _, err := u.Execute(context.Background(), testHost, []string{"8080", "9090", "7070=x"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if store.saves != 1 {
		t.Errorf("Save calls = %d, want 1", store.saves)
	}
}

func TestUp_AllForwardsFailSkipsSave(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	tun.forwardErr[forwarding.Key{Host: testHost, Remote: 8080}] = errBoom
	u := app.NewUp(store, tun, newFakeProber())

	_, err := u.Execute(context.Background(), testHost, []string{"8080"})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if store.saves != 0 {
		t.Errorf("Save calls = %d, want 0", store.saves)
	}
}

func TestUp_StoreErrors(t *testing.T) {
	t.Parallel()
	t.Run("load", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(nil)
		store.loadErr = errBoom
		u := app.NewUp(store, newFakeTunneler(), newFakeProber())
		_, err := u.Execute(context.Background(), testHost, []string{"8080"})
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
	t.Run("save", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(nil)
		store.saveErr = errBoom
		u := app.NewUp(store, newFakeTunneler(), newFakeProber())
		res, err := u.Execute(context.Background(), testHost, []string{"8080"})
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
		if len(res) != 1 {
			t.Errorf("results = %d, want 1 (forward still succeeded)", len(res))
		}
	})
}

func TestUp_AnyFreeError(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	tun := newFakeTunneler()
	prober := newFakeProber(8080, 18080)
	prober.anyFreeErr = errBoom
	u := app.NewUp(store, tun, prober)

	res, err := u.Execute(context.Background(), testHost, []string{"8080"})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(res) != 0 || len(tun.forwarded) != 0 {
		t.Errorf("results=%v forwarded=%v, want none", res, tun.forwarded)
	}
}
