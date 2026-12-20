package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

var errBoom = errors.New("boom")

// seed describes one entry of a test book.
type seed struct {
	Host   forwarding.Host
	Remote forwarding.Port
	Local  forwarding.Port
	Alias  forwarding.Alias
	Active bool
}

func newBook(t *testing.T, seeds ...seed) *forwarding.Book {
	t.Helper()
	b := forwarding.NewBook()
	for _, s := range seeds {
		k := forwarding.Key{Host: s.Host, Remote: s.Remote}
		if err := b.Assign(k, s.Local); err != nil {
			t.Fatalf("seeding Assign(%s): %v", k, err)
		}
		if s.Alias != "" {
			if err := b.SetAlias(k, s.Alias); err != nil {
				t.Fatalf("seeding SetAlias(%s): %v", k, err)
			}
		}
		if s.Active {
			b.MarkActive(k)
		}
	}
	return b
}

// fakeStore is an in-memory ports.StateStore.
type fakeStore struct {
	book     *forwarding.Book
	saves    int
	loads    int
	loadErr  error
	saveErr  error
	lastSave *forwarding.Book
}

func newFakeStore(b *forwarding.Book) *fakeStore {
	if b == nil {
		b = forwarding.NewBook()
	}
	return &fakeStore{book: b}
}

func (f *fakeStore) Load(context.Context) (*forwarding.Book, error) {
	f.loads++
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	return f.book, nil
}

func (f *fakeStore) Save(_ context.Context, b *forwarding.Book) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.lastSave = b
	f.book = b
	return nil
}

// Update mirrors the real store: load, apply fn, save only when fn succeeds
// and the book actually changed.
func (f *fakeStore) Update(ctx context.Context, fn func(*forwarding.Book) error) error {
	b, err := f.Load(ctx)
	if err != nil {
		return err
	}
	before := b.Snapshot()
	if err := fn(b); err != nil {
		return err
	}
	if b.Snapshot().Equal(before) {
		return nil
	}
	return f.Save(ctx, b)
}

// fakeTunneler is an in-memory ports.Tunneler.
type fakeTunneler struct {
	alive      map[forwarding.Host]bool
	aliveErr   map[forwarding.Host]error
	forwardErr map[forwarding.Key]error
	cancelErr  map[forwarding.Key]error
	shutErr    map[forwarding.Host]error

	aliveCalls map[forwarding.Host]int
	forwarded  []forwarding.PortMapping
	cancelled  []forwarding.PortMapping
	shutdowns  []forwarding.Host
}

func newFakeTunneler() *fakeTunneler {
	return &fakeTunneler{
		alive:      map[forwarding.Host]bool{},
		aliveErr:   map[forwarding.Host]error{},
		forwardErr: map[forwarding.Key]error{},
		cancelErr:  map[forwarding.Key]error{},
		shutErr:    map[forwarding.Host]error{},
		aliveCalls: map[forwarding.Host]int{},
	}
}

func (f *fakeTunneler) Forward(_ context.Context, m forwarding.PortMapping) error {
	f.forwarded = append(f.forwarded, m)
	return f.forwardErr[m.Key()]
}

func (f *fakeTunneler) Cancel(_ context.Context, m forwarding.PortMapping) error {
	f.cancelled = append(f.cancelled, m)
	return f.cancelErr[m.Key()]
}

func (f *fakeTunneler) Alive(_ context.Context, h forwarding.Host) (bool, error) {
	f.aliveCalls[h]++
	if err := f.aliveErr[h]; err != nil {
		return false, err
	}
	return f.alive[h], nil
}

func (f *fakeTunneler) Shutdown(_ context.Context, h forwarding.Host) error {
	f.shutdowns = append(f.shutdowns, h)
	return f.shutErr[h]
}

// fakeProber is an in-memory ports.PortProber.
type fakeProber struct {
	busy         map[forwarding.Port]bool
	anyFree      forwarding.Port
	anyFreeErr   error
	anyFreeCalls int
}

func newFakeProber(busy ...forwarding.Port) *fakeProber {
	p := &fakeProber{busy: map[forwarding.Port]bool{}, anyFree: 54321}
	for _, b := range busy {
		p.busy[b] = true
	}
	return p
}

func (f *fakeProber) IsFree(_ context.Context, p forwarding.Port) bool { return !f.busy[p] }

func (f *fakeProber) AnyFree(context.Context) (forwarding.Port, error) {
	f.anyFreeCalls++
	if f.anyFreeErr != nil {
		return 0, f.anyFreeErr
	}
	return f.anyFree, nil
}

// fakeScanner is an in-memory ports.RemoteScanner.
type fakeScanner struct {
	listeners []forwarding.Listener
	err       error
	calls     int
}

func (f *fakeScanner) Scan(context.Context, forwarding.Host) ([]forwarding.Listener, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.listeners, nil
}
