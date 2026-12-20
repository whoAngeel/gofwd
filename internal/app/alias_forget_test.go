package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestAlias_SetsAlias(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Alias: "old"}))

	m, err := app.NewAlias(store).Execute(context.Background(), "old", "api")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if m.Alias != "api" || m.Remote != 8080 {
		t.Errorf("mapping = %+v", m)
	}
	got, _ := store.book.Mapping(forwarding.Key{Host: "h", Remote: 8080})
	if got.Alias != "api" {
		t.Errorf("saved alias = %q, want api", got.Alias)
	}
}

func TestAlias_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		target string
		alias  forwarding.Alias
		want   error
	}{
		{name: "unknown target", target: "h:9999", alias: "x", want: forwarding.ErrUnknownTarget},
		{name: "taken on host", target: "h:80", alias: "web", want: forwarding.ErrAliasTaken},
		{name: "invalid alias", target: "h:80", alias: "Bad Alias", want: forwarding.ErrInvalidAlias},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(newBook(t,
				seed{Host: "h", Remote: 80, Local: 80},
				seed{Host: "h", Remote: 81, Local: 81, Alias: "web"},
			))
			_, err := app.NewAlias(store).Execute(context.Background(), tc.target, tc.alias)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if store.saves != 0 {
				t.Error("state saved despite error")
			}
		})
	}
}

func TestForget_InactiveIsRemoved(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Alias: "api"}))
	tn := newFakeTunneler()

	m, err := app.NewForget(store, tn).Execute(context.Background(), "api", false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if m.Remote != 8080 || m.Local != 8080 {
		t.Errorf("mapping = %+v", m)
	}
	if _, ok := store.book.Mapping(forwarding.Key{Host: "h", Remote: 8080}); ok {
		t.Error("mapping still present")
	}
}

func TestForget_ActiveWithoutForceFails(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Active: true}))
	tn := newFakeTunneler()

	_, err := app.NewForget(store, tn).Execute(context.Background(), "h:8080", false)
	if !errors.Is(err, forwarding.ErrActive) {
		t.Fatalf("err = %v, want ErrActive", err)
	}
	if _, ok := store.book.Mapping(forwarding.Key{Host: "h", Remote: 8080}); !ok {
		t.Error("mapping removed despite error")
	}
}

func TestForget_ActiveForceClosesAndShutsDown(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 8080, Local: 8080, Active: true}))
	tn := newFakeTunneler()
	tn.alive["h"] = true

	if _, err := app.NewForget(store, tn).Execute(context.Background(), "h:8080", true); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(tn.cancelled) != 1 {
		t.Errorf("cancelled = %+v, want one", tn.cancelled)
	}
	if len(tn.shutdowns) != 1 || tn.shutdowns[0] != "h" {
		t.Errorf("shutdowns = %+v, want [h]", tn.shutdowns)
	}
	if len(store.book.Mappings()) != 0 {
		t.Error("mapping still present")
	}
}

func TestForget_ForceKeepsMasterWhenOthersActive(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "h", Remote: 80, Local: 80, Active: true},
		seed{Host: "h", Remote: 81, Local: 81, Active: true},
	))
	tn := newFakeTunneler()
	tn.alive["h"] = true

	if _, err := app.NewForget(store, tn).Execute(context.Background(), "h:80", true); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(tn.shutdowns) != 0 {
		t.Errorf("shutdowns = %+v, want none", tn.shutdowns)
	}
}

func TestForget_ForceDeadMasterSkipsCancel(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 80, Local: 80, Active: true}))
	tn := newFakeTunneler()

	if _, err := app.NewForget(store, tn).Execute(context.Background(), "h:80", true); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(tn.cancelled) != 0 || len(tn.shutdowns) != 0 {
		t.Errorf("cancelled=%+v shutdowns=%+v, want none", tn.cancelled, tn.shutdowns)
	}
}

func TestForget_CancelErrorAborts(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t, seed{Host: "h", Remote: 80, Local: 80, Active: true}))
	tn := newFakeTunneler()
	tn.alive["h"] = true
	tn.cancelErr[forwarding.Key{Host: "h", Remote: 80}] = errBoom

	_, err := app.NewForget(store, tn).Execute(context.Background(), "h:80", true)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if _, ok := store.book.Mapping(forwarding.Key{Host: "h", Remote: 80}); !ok {
		t.Error("mapping removed despite cancel error")
	}
}
