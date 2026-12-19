package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestScan_AnnotatesKnownMappings(t *testing.T) {
	t.Parallel()
	store := newFakeStore(newBook(t,
		seed{Host: "srv", Remote: 8080, Local: 18080, Alias: "web"},
		seed{Host: "srv", Remote: 5432, Local: 5432, Active: true},
		// Same remote port on another host must not match.
		seed{Host: "other", Remote: 9090, Local: 9090, Alias: "x"},
	))
	scanner := &fakeScanner{listeners: []forwarding.Listener{
		{Port: 8080, Process: "node"},
		{Port: 9090, Process: "python"},
		{Port: 5432},
		{Port: 22, Process: "sshd"},
	}}

	got, err := app.NewScan(scanner, store).Execute(context.Background(), "srv")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d entries, want 4", len(got))
	}

	wantPorts := []forwarding.Port{8080, 9090, 5432, 22}
	for i, p := range wantPorts {
		if got[i].Listener.Port != p {
			t.Errorf("entry %d port = %d, want %d (order preserved)", i, got[i].Listener.Port, p)
		}
	}
	if got[0].Listener.Process != "node" {
		t.Errorf("process = %q, want node", got[0].Listener.Process)
	}

	web := got[0].Mapping
	if web == nil || web.Local != 18080 || web.Alias != "web" {
		t.Errorf("8080 mapping = %+v, want local 18080 alias web", web)
	}
	pg := got[2].Mapping
	if pg == nil || pg.Local != 5432 || pg.Alias != "" {
		t.Errorf("5432 mapping = %+v, want local 5432 no alias", pg)
	}
	if got[1].Mapping != nil {
		t.Errorf("9090 mapping = %+v, want nil (belongs to another host)", got[1].Mapping)
	}
	if got[3].Mapping != nil {
		t.Errorf("22 mapping = %+v, want nil", got[3].Mapping)
	}
}

func TestScan_NoListeners(t *testing.T) {
	t.Parallel()
	got, err := app.NewScan(&fakeScanner{}, newFakeStore(nil)).Execute(context.Background(), "srv")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d entries, want 0", len(got))
	}
}

func TestScan_InvalidHost(t *testing.T) {
	t.Parallel()
	scanner := &fakeScanner{}
	_, err := app.NewScan(scanner, newFakeStore(nil)).Execute(context.Background(), "-bad")
	if !errors.Is(err, forwarding.ErrInvalidHost) {
		t.Fatalf("err = %v, want ErrInvalidHost", err)
	}
	if scanner.calls != 0 {
		t.Errorf("Scan called %d times, want 0", scanner.calls)
	}
}

func TestScan_Errors(t *testing.T) {
	t.Parallel()
	t.Run("scanner", func(t *testing.T) {
		t.Parallel()
		_, err := app.NewScan(&fakeScanner{err: errBoom}, newFakeStore(nil)).Execute(context.Background(), "srv")
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
	t.Run("load", func(t *testing.T) {
		t.Parallel()
		store := newFakeStore(nil)
		store.loadErr = errBoom
		_, err := app.NewScan(&fakeScanner{}, store).Execute(context.Background(), "srv")
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
}
