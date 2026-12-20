package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestList_Status(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		alive bool
		busy  bool
		want  forwarding.Status
	}{
		{name: "alive and local busy is up", alive: true, busy: true, want: forwarding.StatusUp},
		{name: "alive and local free is stale", alive: true, busy: false, want: forwarding.StatusStale},
		{name: "dead master and local free is stale", alive: false, busy: false, want: forwarding.StatusStale},
		{name: "dead master and local busy is stale", alive: false, busy: true, want: forwarding.StatusStale},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(newBook(t, seed{Host: "a", Remote: 8080, Local: 18080, Alias: "api", Active: true}))
			tun := newFakeTunneler()
			tun.alive["a"] = tc.alive
			prober := newFakeProber()
			if tc.busy {
				prober.busy[18080] = true
			}

			got, err := app.NewList(store, tun, prober).Execute(context.Background(), false)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d tunnels, want 1", len(got))
			}
			if got[0].Status != tc.want {
				t.Errorf("Status = %v, want %v", got[0].Status, tc.want)
			}
			wantMapping := forwarding.PortMapping{Host: "a", Remote: 8080, Local: 18080, Alias: "api"}
			if got[0].PortMapping != wantMapping {
				t.Errorf("mapping = %+v, want %+v", got[0].PortMapping, wantMapping)
			}
		})
	}
}

func TestList_AliveCalledOncePerHost(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "a", Remote: 8080, Local: 8080, Active: true},
		seed{Host: "a", Remote: 9090, Local: 9090, Active: true},
		seed{Host: "a", Remote: 7070, Local: 7070, Active: true},
		seed{Host: "b", Remote: 80, Local: 8081, Active: true},
		seed{Host: "b", Remote: 81, Local: 8082},
	))
	tun := newFakeTunneler()
	tun.alive["a"] = true
	prober := newFakeProber()
	prober.busy[8080] = true

	got, err := app.NewList(store, tun, prober).Execute(context.Background(), false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d tunnels, want 4 (inactive excluded)", len(got))
	}
	if tun.aliveCalls["a"] != 1 || tun.aliveCalls["b"] != 1 {
		t.Errorf("Alive calls = %v, want 1 per host", tun.aliveCalls)
	}
	wantStatus := map[forwarding.Key]forwarding.Status{
		{Host: "a", Remote: 8080}: forwarding.StatusUp,
		{Host: "a", Remote: 9090}: forwarding.StatusStale,
		{Host: "a", Remote: 7070}: forwarding.StatusStale,
		{Host: "b", Remote: 80}:   forwarding.StatusStale,
	}
	for _, tn := range got {
		if want := wantStatus[tn.Key()]; tn.Status != want {
			t.Errorf("%s status = %v, want %v", tn.Key(), tn.Status, want)
		}
	}
}

func TestList_SortedByHostThenRemote(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "b", Remote: 80, Local: 80, Active: true},
		seed{Host: "a", Remote: 9090, Local: 9090, Active: true},
		seed{Host: "a", Remote: 8080, Local: 8080, Active: true},
	))
	got, err := app.NewList(store, newFakeTunneler(), newFakeProber()).Execute(context.Background(), false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := []forwarding.Key{{Host: "a", Remote: 8080}, {Host: "a", Remote: 9090}, {Host: "b", Remote: 80}}
	if len(got) != len(want) {
		t.Fatalf("got %d tunnels, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Key() != want[i] {
			t.Errorf("got[%d] = %s, want %s", i, got[i].Key(), want[i])
		}
	}
}

func TestList_AllIncludesDown(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "b", Remote: 81, Local: 8082},
		seed{Host: "b", Remote: 80, Local: 8081, Active: true},
		seed{Host: "a", Remote: 9090, Local: 9090, Alias: "old"},
		seed{Host: "a", Remote: 8080, Local: 8080, Active: true},
		// A host with only inactive mappings must not be probed.
		seed{Host: "c", Remote: 70, Local: 7070},
	))
	tun := newFakeTunneler()
	tun.alive["a"] = true
	prober := newFakeProber()
	prober.busy[8080] = true

	got, err := app.NewList(store, tun, prober).Execute(context.Background(), true)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := []struct {
		key    forwarding.Key
		status forwarding.Status
	}{
		{forwarding.Key{Host: "a", Remote: 8080}, forwarding.StatusUp},
		{forwarding.Key{Host: "a", Remote: 9090}, forwarding.StatusDown},
		{forwarding.Key{Host: "b", Remote: 80}, forwarding.StatusStale},
		{forwarding.Key{Host: "b", Remote: 81}, forwarding.StatusDown},
		{forwarding.Key{Host: "c", Remote: 70}, forwarding.StatusDown},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tunnels, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Key() != w.key || got[i].Status != w.status {
			t.Errorf("got[%d] = %s %v, want %s %v", i, got[i].Key(), got[i].Status, w.key, w.status)
		}
	}
	if got[1].Alias != "old" || got[1].Local != 9090 {
		t.Errorf("down row lost its mapping: %+v", got[1].PortMapping)
	}
	if tun.aliveCalls["a"] != 1 || tun.aliveCalls["b"] != 1 || tun.aliveCalls["c"] != 0 {
		t.Errorf("Alive calls = %v, want a:1 b:1 c:0", tun.aliveCalls)
	}
}

func TestList_Empty(t *testing.T) {
	t.Parallel()
	got, err := app.NewList(newFakeStore(nil), newFakeTunneler(), newFakeProber()).Execute(context.Background(), false)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d tunnels, want 0", len(got))
	}
}

func TestList_Errors(t *testing.T) {
	t.Parallel()
	t.Run("load", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(nil)
		store.loadErr = errBoom
		_, err := app.NewList(store, newFakeTunneler(), newFakeProber()).Execute(context.Background(), false)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
	t.Run("alive", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(newBook(t, seed{Host: "a", Remote: 8080, Local: 8080, Active: true}))
		tun := newFakeTunneler()
		tun.aliveErr["a"] = errBoom
		_, err := app.NewList(store, tun, newFakeProber()).Execute(context.Background(), false)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
}
