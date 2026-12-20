package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func withProfile(t *testing.T, b *forwarding.Book, h forwarding.Host, name forwarding.Profile, ps ...forwarding.Port) *forwarding.Book {
	t.Helper()
	if err := b.SaveProfile(h, name, ps); err != nil {
		t.Fatalf("seeding SaveProfile(%s, %s): %v", h, name, err)
	}
	return b
}

// seeded returns a book factory seeded with the given mappings.
func seeded(seeds ...seed) func(*testing.T) *forwarding.Book {
	return func(t *testing.T) *forwarding.Book {
		return newBook(t, seeds...)
	}
}

// profiled returns a book factory with one profile saved.
func profiled(h forwarding.Host, name forwarding.Profile, ps ...forwarding.Port) func(*testing.T) *forwarding.Book {
	return func(t *testing.T) *forwarding.Book {
		return withProfile(t, forwarding.NewBook(), h, name, ps...)
	}
}

func TestProfileSave(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		book      func(*testing.T) *forwarding.Book
		profile   forwarding.Profile
		targets   []string
		wantPorts []forwarding.Port
		wantErr   error
		wantLocal map[forwarding.Port]forwarding.Port // remote -> local mappings expected
		wantAlias map[forwarding.Port]forwarding.Alias
	}{
		{
			name:      "ports sorted and deduped",
			profile:   "app",
			targets:   []string{"8080", "5432", "8080"},
			wantPorts: []forwarding.Port{5432, 8080},
		},
		{
			name:      "bare ports create no mapping",
			profile:   "app",
			targets:   []string{"8080"},
			wantPorts: []forwarding.Port{8080},
		},
		{
			name:      "port=alias creates mapping with chosen local port",
			profile:   "app",
			targets:   []string{"8080=web", "5432=db"},
			wantPorts: []forwarding.Port{5432, 8080},
			wantLocal: map[forwarding.Port]forwarding.Port{8080: 8080, 5432: 5432},
			wantAlias: map[forwarding.Port]forwarding.Alias{8080: "web", 5432: "db"},
		},
		{
			name:      "bare alias resolves to existing mapping",
			book:      seeded(seed{Host: testHost, Remote: 3000, Local: 3000, Alias: "api"}),
			profile:   "app",
			targets:   []string{"api"},
			wantPorts: []forwarding.Port{3000},
		},
		{
			name:    "unknown alias",
			profile: "app",
			targets: []string{"nope"},
			wantErr: forwarding.ErrUnknownTarget,
		},
		{
			name:    "alias held by another port",
			book:    seeded(seed{Host: testHost, Remote: 3000, Local: 3000, Alias: "web"}),
			profile: "app",
			targets: []string{"8080=web"},
			wantErr: forwarding.ErrAliasTaken,
		},
		{
			name:      "overwrite replaces previous ports",
			book:      profiled(testHost, "app", 1, 2, 3),
			profile:   "app",
			targets:   []string{"8080"},
			wantPorts: []forwarding.Port{8080},
		},
		{
			name:    "invalid profile name",
			profile: "Bad Name",
			targets: []string{"8080"},
			wantErr: forwarding.ErrInvalidProfile,
		},
		{
			name:    "no targets",
			profile: "app",
			wantErr: forwarding.ErrNoTargets,
		},
		{
			name:    "invalid target",
			profile: "app",
			targets: []string{"99999"},
			wantErr: forwarding.ErrInvalidPort,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var book *forwarding.Book
			if tc.book != nil {
				book = tc.book(t)
			}
			store := newFakeStore(book)
			tun := newFakeTunneler()
			ps := app.NewProfileSave(store, newFakeProber())

			got, err := ps.Execute(context.Background(), testHost, tc.profile, tc.targets)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if !slices.Equal(got.Ports, tc.wantPorts) {
				t.Errorf("returned ports = %v, want %v", got.Ports, tc.wantPorts)
			}
			stored, ok := store.book.Profile(testHost, tc.profile)
			if !ok || !slices.Equal(stored, tc.wantPorts) {
				t.Errorf("stored ports = %v ok=%v, want %v", stored, ok, tc.wantPorts)
			}
			for remote, local := range tc.wantLocal {
				m, ok := store.book.Mapping(forwarding.Key{Host: testHost, Remote: remote})
				if !ok || m.Local != local || m.Alias != tc.wantAlias[remote] {
					t.Errorf("mapping %d = %+v ok=%v, want local %d alias %q", remote, m, ok, local, tc.wantAlias[remote])
				}
			}
			if tc.wantLocal == nil && tc.book == nil {
				if n := len(store.book.Mappings()); n != 0 {
					t.Errorf("%d mappings created, want 0", n)
				}
			}
			if len(tun.forwarded) != 0 || len(store.book.Active()) != 0 {
				t.Error("ProfileSave must not open tunnels")
			}
		})
	}
}

func TestProfileSave_FailureLeavesStateUntouched(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	ps := app.NewProfileSave(store, newFakeProber())

	_, err := ps.Execute(context.Background(), testHost, "app", []string{"8080=web", "nope"})
	if !errors.Is(err, forwarding.ErrUnknownTarget) {
		t.Fatalf("err = %v, want ErrUnknownTarget", err)
	}
	if store.saves != 0 {
		t.Errorf("Save calls = %d, want 0", store.saves)
	}
}

func TestProfileList(t *testing.T) {
	t.Parallel()
	book := forwarding.NewBook()
	withProfile(t, book, "b", "web", 80)
	withProfile(t, book, "a", "zed", 2)
	withProfile(t, book, "a", "app", 9, 1)

	tests := []struct {
		name string
		host forwarding.Host
		want []string // "host/name"
	}{
		{name: "all sorted", want: []string{"a/app", "a/zed", "b/web"}},
		{name: "filtered by host", host: "a", want: []string{"a/app", "a/zed"}},
		{name: "host without profiles", host: "c"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := app.NewProfileList(newFakeStore(book)).Execute(context.Background(), tc.host)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			var names []string
			for _, e := range got {
				names = append(names, string(e.Host)+"/"+string(e.Name))
			}
			if !slices.Equal(names, tc.want) {
				t.Errorf("profiles = %v, want %v", names, tc.want)
			}
		})
	}
}

func TestProfileList_LoadError(t *testing.T) {
	t.Parallel()
	store := newFakeStore(nil)
	store.loadErr = errBoom
	if _, err := app.NewProfileList(store).Execute(context.Background(), ""); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

func TestProfileRemove(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		host    forwarding.Host
		profile forwarding.Profile
		wantErr error
	}{
		{name: "existing", host: testHost, profile: "app"},
		{name: "unknown profile", host: testHost, profile: "nope", wantErr: forwarding.ErrUnknownProfile},
		{name: "other host", host: "other", profile: "app", wantErr: forwarding.ErrUnknownProfile},
		{name: "invalid name", host: testHost, profile: "Bad Name", wantErr: forwarding.ErrInvalidProfile},
		{name: "invalid host", host: "-x", profile: "app", wantErr: forwarding.ErrInvalidHost},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(withProfile(t, forwarding.NewBook(), testHost, "app", 8080))
			err := app.NewProfileRemove(store).Execute(context.Background(), tc.host, tc.profile)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if _, ok := store.book.Profile(tc.host, tc.profile); ok {
				t.Error("profile still present after remove")
			}
		})
	}
}

func TestUp_Profile(t *testing.T) {
	t.Parallel()
	profileBook := func(t *testing.T, seeds ...seed) *forwarding.Book {
		return withProfile(t, newBook(t, seeds...), testHost, "app", 5432, 8080)
	}
	tests := []struct {
		name       string
		book       func(*testing.T) *forwarding.Book
		targets    []string
		wantRemote []forwarding.Port // in result order
		wantAlias  map[forwarding.Port]forwarding.Alias
		wantErr    error
	}{
		{
			name:       "@profile expands to its ports",
			book:       func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets:    []string{"@app"},
			wantRemote: []forwarding.Port{5432, 8080},
		},
		{
			name:       "mixing @profile and a port",
			book:       func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets:    []string{"@app", "9000"},
			wantRemote: []forwarding.Port{5432, 8080, 9000},
		},
		{
			name:       "plain port already in profile is opened once",
			book:       func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets:    []string{"8080", "@app"},
			wantRemote: []forwarding.Port{8080, 5432},
		},
		{
			name:       "plain alias spec wins over profile expansion",
			book:       func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets:    []string{"@app", "8080=web"},
			wantRemote: []forwarding.Port{5432, 8080},
			wantAlias:  map[forwarding.Port]forwarding.Alias{8080: "web"},
		},
		{
			name: "profile members keep saved aliases",
			book: func(t *testing.T) *forwarding.Book {
				return profileBook(t, seed{Host: testHost, Remote: 5432, Local: 5432, Alias: "db"})
			},
			targets:    []string{"@app"},
			wantRemote: []forwarding.Port{5432, 8080},
			wantAlias:  map[forwarding.Port]forwarding.Alias{5432: "db"},
		},
		{
			name:    "unknown profile",
			book:    func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets: []string{"@nope"},
			wantErr: forwarding.ErrUnknownProfile,
		},
		{
			name:    "profile of another host is unknown",
			book:    profiled("other", "app", 80),
			targets: []string{"@app"},
			wantErr: forwarding.ErrUnknownProfile,
		},
		{
			name:       "unknown profile does not stop other targets",
			book:       func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets:    []string{"@nope", "9000"},
			wantRemote: []forwarding.Port{9000},
			wantErr:    forwarding.ErrUnknownProfile,
		},
		{
			name:    "invalid profile name",
			book:    func(t *testing.T) *forwarding.Book { return profileBook(t) },
			targets: []string{"@Bad Name"},
			wantErr: forwarding.ErrInvalidProfile,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(tc.book(t))
			u := app.NewUp(store, newFakeTunneler(), newFakeProber())

			res, err := u.Execute(context.Background(), testHost, tc.targets)
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && err != nil {
				t.Fatalf("Execute: %v", err)
			}
			var got []forwarding.Port
			for _, r := range res {
				got = append(got, r.Mapping.Remote)
				if want, ok := tc.wantAlias[r.Mapping.Remote]; ok && r.Mapping.Alias != want {
					t.Errorf("alias of %d = %q, want %q", r.Mapping.Remote, r.Mapping.Alias, want)
				}
			}
			if !slices.Equal(got, tc.wantRemote) {
				t.Errorf("opened remotes = %v, want %v", got, tc.wantRemote)
			}
		})
	}
}

func TestDown_Profile(t *testing.T) {
	t.Parallel()
	// Host "a": 8080 and 9090 active, 7070 inactive; profile "app" has all
	// three plus 6060, which has no mapping at all. Host "b" has its own
	// "app" profile, making the bare name ambiguous.
	build := func(t *testing.T) *forwarding.Book {
		b := downBook(t)
		withProfile(t, b, "a", "app", 6060, 7070, 8080, 9090)
		withProfile(t, b, "a", "solo", 7070)
		withProfile(t, b, "b", "app", 80)
		withProfile(t, b, "b", "web", 80)
		return b
	}
	tests := []struct {
		name       string
		target     string
		wantClosed []forwarding.Key
		wantErr    error
	}{
		{
			name:       "host:@profile closes only active members",
			target:     "a:@app",
			wantClosed: []forwarding.Key{{Host: "a", Remote: 8080}, {Host: "a", Remote: 9090}},
		},
		{
			name:       "@profile resolved by unique name",
			target:     "@web",
			wantClosed: []forwarding.Key{{Host: "b", Remote: 80}},
		},
		{
			name:    "ambiguous profile across hosts",
			target:  "@app",
			wantErr: forwarding.ErrAmbiguousProfile,
		},
		{
			name:    "unknown profile",
			target:  "@nope",
			wantErr: forwarding.ErrUnknownProfile,
		},
		{
			name:    "unknown profile on given host",
			target:  "b:@solo",
			wantErr: forwarding.ErrUnknownProfile,
		},
		{
			name:    "no active members",
			target:  "@solo",
			wantErr: forwarding.ErrUnknownTarget,
		},
		{
			name:    "invalid host in reference",
			target:  "-x:@app",
			wantErr: forwarding.ErrInvalidHost,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore(build(t))
			d := app.NewDown(store, aliveTunneler("a", "b"))

			closed, err := d.Execute(context.Background(), []string{tc.target}, false)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if len(closed) != 0 {
					t.Errorf("closed = %v, want none", closed)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			var got []forwarding.Key
			for _, m := range closed {
				got = append(got, m.Key())
			}
			if !slices.Equal(got, tc.wantClosed) {
				t.Errorf("closed = %v, want %v", got, tc.wantClosed)
			}
			for _, k := range tc.wantClosed {
				if store.book.IsActive(k) {
					t.Errorf("%s still active", k)
				}
			}
			if _, ok := store.book.Profile("a", "app"); !ok {
				t.Error("down must not remove profiles")
			}
		})
	}
}

func TestSnapshotEqual_Profiles(t *testing.T) {
	t.Parallel()
	a := withProfile(t, forwarding.NewBook(), testHost, "app", 1, 2)
	b := withProfile(t, forwarding.NewBook(), testHost, "app", 2, 1)
	if !a.Snapshot().Equal(b.Snapshot()) {
		t.Error("snapshots with same profile ports must be equal")
	}
	withProfile(t, b, testHost, "app", 3)
	if a.Snapshot().Equal(b.Snapshot()) {
		t.Error("snapshots with different profile ports must differ")
	}
}
