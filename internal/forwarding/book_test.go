package forwarding_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func mustAssign(t *testing.T, b *forwarding.Book, k forwarding.Key, local forwarding.Port) {
	t.Helper()
	if err := b.Assign(k, local); err != nil {
		t.Fatalf("Assign(%s, %d): %v", k, local, err)
	}
}

func mustAlias(t *testing.T, b *forwarding.Book, k forwarding.Key, a forwarding.Alias) {
	t.Helper()
	if err := b.SetAlias(k, a); err != nil {
		t.Fatalf("SetAlias(%s, %q): %v", k, a, err)
	}
}

func TestBookAssign(t *testing.T) {
	t.Parallel()

	t.Run("creates entry", func(t *testing.T) {
		t.Parallel()
		b := forwarding.NewBook()
		k := forwarding.Key{Host: "h", Remote: 80}
		mustAssign(t, b, k, 8080)
		m, ok := b.Mapping(k)
		if !ok {
			t.Fatal("Mapping not found after Assign")
		}
		want := forwarding.PortMapping{Host: "h", Remote: 80, Local: 8080}
		if m != want {
			t.Fatalf("Mapping = %+v, want %+v", m, want)
		}
	})

	t.Run("keeps alias when reassigning", func(t *testing.T) {
		t.Parallel()
		b := forwarding.NewBook()
		k := forwarding.Key{Host: "h", Remote: 80}
		mustAssign(t, b, k, 8080)
		mustAlias(t, b, k, "web")
		mustAssign(t, b, k, 9090)
		m, _ := b.Mapping(k)
		if m.Local != 9090 || m.Alias != "web" {
			t.Fatalf("Mapping = %+v, want local 9090 alias web", m)
		}
	})

	t.Run("unknown key has no mapping", func(t *testing.T) {
		t.Parallel()
		b := forwarding.NewBook()
		if _, ok := b.Mapping(forwarding.Key{Host: "h", Remote: 80}); ok {
			t.Fatal("Mapping reported ok for unknown key")
		}
	})

	invalid := []struct {
		name    string
		key     forwarding.Key
		local   forwarding.Port
		wantErr error
	}{
		{"invalid host", forwarding.Key{Host: "", Remote: 80}, 80, forwarding.ErrInvalidHost},
		{"invalid remote", forwarding.Key{Host: "h", Remote: 0}, 80, forwarding.ErrInvalidPort},
		{"invalid local", forwarding.Key{Host: "h", Remote: 80}, 70000, forwarding.ErrInvalidPort},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := forwarding.NewBook()
			err := b.Assign(tc.key, tc.local)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Assign error = %v, want %v", err, tc.wantErr)
			}
			if len(b.Mappings()) != 0 {
				t.Fatal("book modified despite error")
			}
		})
	}
}

func TestBookSetAlias(t *testing.T) {
	t.Parallel()

	a := forwarding.Key{Host: "h1", Remote: 80}
	b2 := forwarding.Key{Host: "h1", Remote: 81}
	c := forwarding.Key{Host: "h2", Remote: 80}

	newBook := func(t *testing.T) *forwarding.Book {
		t.Helper()
		b := forwarding.NewBook()
		mustAssign(t, b, a, 8080)
		mustAssign(t, b, b2, 8081)
		mustAssign(t, b, c, 8082)
		return b
	}

	tests := []struct {
		name    string
		preset  *forwarding.Key // key that already holds the alias "web", if any
		key     forwarding.Key
		alias   forwarding.Alias
		wantErr error
	}{
		{"simple", nil, a, "web", nil},
		{"same alias on different hosts is fine", &a, c, "web", nil},
		{"same alias on same host conflicts", &a, b2, "web", forwarding.ErrAliasTaken},
		{"same alias on same key is a no-op", &a, a, "web", nil},
		{"unknown key", nil, forwarding.Key{Host: "h9", Remote: 1}, "web", forwarding.ErrUnknownTarget},
		{"invalid alias", nil, a, "Bad", forwarding.ErrInvalidAlias},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := newBook(t)
			if tc.preset != nil {
				mustAlias(t, b, *tc.preset, "web")
			}
			err := b.SetAlias(tc.key, tc.alias)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("SetAlias error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				m, _ := b.Mapping(tc.key)
				if m.Alias != tc.alias {
					t.Fatalf("alias = %q, want %q", m.Alias, tc.alias)
				}
			}
		})
	}
}

func TestBookResolve(t *testing.T) {
	t.Parallel()

	b := forwarding.NewBook()
	k := forwarding.Key{Host: "h1", Remote: 80}
	mustAssign(t, b, k, 8080)
	mustAlias(t, b, k, "web")
	other := forwarding.Key{Host: "h2", Remote: 90}
	mustAssign(t, b, other, 9090)
	mustAlias(t, b, other, "db")

	tests := []struct {
		name    string
		host    forwarding.Host
		target  forwarding.Target
		want    forwarding.Key
		wantErr error
	}{
		{"port without entry", "h1", forwarding.Target{Port: 1234}, forwarding.Key{Host: "h1", Remote: 1234}, nil},
		{"port with entry", "h1", forwarding.Target{Port: 80}, k, nil},
		{"alias", "h1", forwarding.Target{Alias: "web"}, k, nil},
		{"port wins over alias", "h1", forwarding.Target{Port: 443, Alias: "web"}, forwarding.Key{Host: "h1", Remote: 443}, nil},
		{"alias on wrong host", "h1", forwarding.Target{Alias: "db"}, forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"unknown alias", "h1", forwarding.Target{Alias: "nope"}, forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"empty target", "h1", forwarding.Target{}, forwarding.Key{}, forwarding.ErrUnknownTarget},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := b.Resolve(tc.host, tc.target)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Resolve error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Fatalf("Resolve = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestBookResolveAny(t *testing.T) {
	t.Parallel()

	b := forwarding.NewBook()
	a80 := forwarding.Key{Host: "h1", Remote: 80}
	a90 := forwarding.Key{Host: "h1", Remote: 90}
	b80 := forwarding.Key{Host: "h2", Remote: 80}
	mustAssign(t, b, a80, 8080)
	mustAssign(t, b, a90, 9090)
	mustAssign(t, b, b80, 8081)
	mustAlias(t, b, a80, "api")
	mustAlias(t, b, a90, "db")
	mustAlias(t, b, b80, "api")

	tests := []struct {
		name    string
		in      string
		want    forwarding.Key
		wantErr error
	}{
		{"host:port", "h1:80", a80, nil},
		{"host:port other host", "h2:80", b80, nil},
		{"host:port unknown entry", "h1:81", forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"host:port invalid port", "h1:0", forwarding.Key{}, forwarding.ErrInvalidPort},
		{"host:alias", "h2:api", b80, nil},
		{"host:alias unknown", "h1:nope", forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"host:alias invalid host", ":api", forwarding.Key{}, forwarding.ErrInvalidHost},
		{"host:alias invalid alias", "h1:Bad", forwarding.Key{}, forwarding.ErrInvalidAlias},
		{"unique bare alias", "db", a90, nil},
		{"ambiguous bare alias", "api", forwarding.Key{}, forwarding.ErrAmbiguousAlias},
		{"unknown bare alias", "zzz", forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"invalid bare alias", "Bad", forwarding.Key{}, forwarding.ErrInvalidAlias},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := b.ResolveAny(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ResolveAny(%q) error = %v, want %v", tc.in, err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Fatalf("ResolveAny(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestBookActive(t *testing.T) {
	t.Parallel()

	k1 := forwarding.Key{Host: "b", Remote: 80}
	k2 := forwarding.Key{Host: "a", Remote: 443}
	k3 := forwarding.Key{Host: "a", Remote: 22}
	k4 := forwarding.Key{Host: "c", Remote: 1}

	b := forwarding.NewBook()
	for i, k := range []forwarding.Key{k1, k2, k3, k4} {
		mustAssign(t, b, k, forwarding.Port(2000+i))
	}

	t.Run("nothing active initially", func(t *testing.T) {
		t.Parallel()
		if got := forwarding.NewBook().Active(); len(got) != 0 {
			t.Fatalf("Active() = %v, want empty", got)
		}
	})

	b.MarkActive(k1)
	b.MarkActive(k2)
	b.MarkActive(k3)
	b.MarkActive(forwarding.Key{Host: "ghost", Remote: 5}) // no entry: ignored

	keysOf := func(ms []forwarding.PortMapping) []forwarding.Key {
		out := make([]forwarding.Key, 0, len(ms))
		for _, m := range ms {
			out = append(out, m.Key())
		}
		return out
	}

	t.Run("sorted by host then port", func(t *testing.T) {
		t.Parallel()
		got := keysOf(b.Active())
		want := []forwarding.Key{k3, k2, k1}
		if !slices.Equal(got, want) {
			t.Fatalf("Active() = %v, want %v", got, want)
		}
	})

	t.Run("ignores keys without entry", func(t *testing.T) {
		t.Parallel()
		if b.IsActive(forwarding.Key{Host: "ghost", Remote: 5}) {
			t.Fatal("ghost key reported active")
		}
	})

	t.Run("active for host", func(t *testing.T) {
		t.Parallel()
		got := keysOf(b.ActiveForHost("a"))
		want := []forwarding.Key{k3, k2}
		if !slices.Equal(got, want) {
			t.Fatalf("ActiveForHost(a) = %v, want %v", got, want)
		}
	})

	t.Run("mappings include inactive and are sorted", func(t *testing.T) {
		t.Parallel()
		got := keysOf(b.Mappings())
		want := []forwarding.Key{k3, k2, k1, k4}
		if !slices.Equal(got, want) {
			t.Fatalf("Mappings() = %v, want %v", got, want)
		}
	})

	t.Run("mark inactive", func(t *testing.T) {
		t.Parallel()
		c := forwarding.NewBook()
		mustAssign(t, c, k1, 2000)
		c.MarkActive(k1)
		if !c.IsActive(k1) {
			t.Fatal("expected active")
		}
		c.MarkInactive(k1)
		if c.IsActive(k1) {
			t.Fatal("expected inactive")
		}
		if _, ok := c.Mapping(k1); !ok {
			t.Fatal("MarkInactive must keep the entry")
		}
	})
}

func TestBookHostLocalInUse(t *testing.T) {
	t.Parallel()

	k1 := forwarding.Key{Host: "h", Remote: 80}
	k2 := forwarding.Key{Host: "h", Remote: 81}
	b := forwarding.NewBook()
	mustAssign(t, b, k1, 8080)
	mustAssign(t, b, k2, 8081)

	tests := []struct {
		name   string
		local  forwarding.Port
		except forwarding.Key
		want   bool
	}{
		{"held by another key", 8080, k2, true},
		{"held only by excepted key", 8080, k1, false},
		{"free port", 9999, k1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := b.HostLocalInUse(tc.local, tc.except); got != tc.want {
				t.Fatalf("HostLocalInUse(%d, %s) = %v, want %v", tc.local, tc.except, got, tc.want)
			}
		})
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	t.Parallel()

	k1 := forwarding.Key{Host: "h1", Remote: 80}
	k2 := forwarding.Key{Host: "h1", Remote: 81}
	k3 := forwarding.Key{Host: "h2", Remote: 80}
	b := forwarding.NewBook()
	mustAssign(t, b, k1, 8080)
	mustAssign(t, b, k2, 8081)
	mustAssign(t, b, k3, 8082)
	mustAlias(t, b, k1, "web")
	mustAlias(t, b, k3, "web")
	b.MarkActive(k3)
	b.MarkActive(k1)

	snap := b.Snapshot()
	if wantActive := []forwarding.Key{k1, k3}; !slices.Equal(snap.Active, wantActive) {
		t.Fatalf("Snapshot.Active = %v, want sorted %v", snap.Active, wantActive)
	}

	restored, err := forwarding.RestoreBook(snap)
	if err != nil {
		t.Fatalf("RestoreBook: %v", err)
	}
	if got, want := restored.Mappings(), b.Mappings(); !slices.Equal(got, want) {
		t.Fatalf("Mappings = %v, want %v", got, want)
	}
	if got, want := restored.Active(), b.Active(); !slices.Equal(got, want) {
		t.Fatalf("Active = %v, want %v", got, want)
	}

	// The snapshot is a copy: mutating the book afterwards must not affect it.
	mustAssign(t, b, forwarding.Key{Host: "h3", Remote: 1}, 1111)
	if _, ok := snap.Entries[forwarding.Key{Host: "h3", Remote: 1}]; ok {
		t.Fatal("snapshot shares state with the book")
	}
}

func TestRestoreBookRejects(t *testing.T) {
	t.Parallel()

	k1 := forwarding.Key{Host: "h", Remote: 80}
	k2 := forwarding.Key{Host: "h", Remote: 81}
	other := forwarding.Key{Host: "x", Remote: 80}

	tests := []struct {
		name    string
		snap    forwarding.Snapshot
		wantErr error
	}{
		{"duplicate alias on same host", forwarding.Snapshot{Entries: map[forwarding.Key]forwarding.Entry{
			k1: {Local: 1000, Alias: "web"},
			k2: {Local: 1001, Alias: "web"},
		}}, forwarding.ErrAliasTaken},
		{"active key without entry", forwarding.Snapshot{
			Entries: map[forwarding.Key]forwarding.Entry{k1: {Local: 1000}},
			Active:  []forwarding.Key{other},
		}, forwarding.ErrUnknownTarget},
		{"invalid alias", forwarding.Snapshot{Entries: map[forwarding.Key]forwarding.Entry{
			k1: {Local: 1000, Alias: "BAD"},
		}}, forwarding.ErrInvalidAlias},
		{"invalid local port", forwarding.Snapshot{Entries: map[forwarding.Key]forwarding.Entry{
			k1: {Local: 0},
		}}, forwarding.ErrInvalidPort},
		{"invalid host", forwarding.Snapshot{Entries: map[forwarding.Key]forwarding.Entry{
			{Host: "", Remote: 80}: {Local: 1000},
		}}, forwarding.ErrInvalidHost},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, err := forwarding.RestoreBook(tc.snap)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("RestoreBook error = %v, want %v", err, tc.wantErr)
			}
			if b != nil {
				t.Fatal("RestoreBook returned a book alongside an error")
			}
		})
	}

	t.Run("same alias on different hosts is accepted", func(t *testing.T) {
		t.Parallel()
		_, err := forwarding.RestoreBook(forwarding.Snapshot{Entries: map[forwarding.Key]forwarding.Entry{
			k1:    {Local: 1000, Alias: "web"},
			other: {Local: 1001, Alias: "web"},
		}})
		if err != nil {
			t.Fatalf("RestoreBook: %v", err)
		}
	})
}
