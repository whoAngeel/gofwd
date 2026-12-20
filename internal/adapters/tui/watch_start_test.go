package tui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestInitWatchRestoresImmediately(t *testing.T) {
	f := newFakes()
	d := f.deps()
	d.Watch = true
	m := New(context.Background(), d)

	if !m.restoring || m.status != restoringStatus {
		t.Fatalf("restoring=%v status=%q, want in flight with %q", m.restoring, m.status, restoringStatus)
	}

	// Run every command of Init's batch concurrently (the tick commands wait on
	// timers) and wait for the restore result.
	batch, ok := m.Init()().(tea.BatchMsg)
	if !ok {
		t.Fatal("Init must return a batch")
	}
	out := make(chan tea.Msg, len(batch))
	for _, c := range batch {
		go func() { out <- c() }()
	}
	var msg tea.Msg
	for msg == nil {
		select {
		case got := <-out:
			if _, ok := got.(autoRestoreMsg); ok {
				msg = got
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Init did not trigger an immediate restore")
		}
	}
	if f.restore.calls != 1 {
		t.Fatalf("restore calls = %d, want 1", f.restore.calls)
	}
	m, _ = step(t, m, msg)
	if m.restoring {
		t.Error("restoring must clear when the startup pass ends")
	}
	if m.status != "" {
		t.Errorf("status = %q, want cleared when nothing was restored", m.status)
	}
}

func TestInitWithoutWatchDoesNotRestore(t *testing.T) {
	f := newFakes()
	m := New(context.Background(), f.deps())
	if m.restoring {
		t.Error("restoring must be off without watch")
	}
	// Init batches list + refresh tick only; nothing here may call Restore.
	if f.restore.calls != 0 {
		t.Errorf("restore calls = %d, want 0", f.restore.calls)
	}
}

func TestToggleWatchOnRestoresImmediately(t *testing.T) {
	f := newFakes()
	m := loaded(t, f)

	m, cmd := step(t, m, keyText("w"))
	if !m.watch || !m.restoring {
		t.Fatalf("watch=%v restoring=%v, want both on", m.watch, m.restoring)
	}
	if cmd == nil {
		t.Fatal("want a command")
	}
	// The batch holds the restore and the watch tick; run the restore only.
	msg := m.autoRestoreCmd()()
	if f.restore.calls != 1 {
		t.Fatalf("restore calls = %d, want 1", f.restore.calls)
	}
	m, _ = step(t, m, msg)
	if m.restoring {
		t.Error("restoring must clear after the pass")
	}

	// Off and on again while a restore is in flight: no second restore.
	m, _ = step(t, m, keyText("w")) // off
	m.restoring = true
	m, cmd = step(t, m, keyText("w")) // on, but one is in flight
	if cmd == nil || !m.watch {
		t.Fatalf("watch=%v cmd=%v", m.watch, cmd != nil)
	}
	if f.restore.calls != 1 {
		t.Errorf("restore calls = %d, want still 1", f.restore.calls)
	}
}
